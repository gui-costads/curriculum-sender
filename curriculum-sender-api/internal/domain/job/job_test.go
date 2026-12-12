package job

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestParseURL_Normalizes(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://jobs.example.com/vaga/123", "https://jobs.example.com/vaga/123"},
		{"  https://jobs.example.com/vaga/123  ", "https://jobs.example.com/vaga/123"},
		{"HTTPS://Jobs.EXAMPLE.com/Vaga/123", "https://jobs.example.com/Vaga/123"}, // path is case-sensitive
		{"https://jobs.example.com/vaga/123#apply", "https://jobs.example.com/vaga/123"},
		{"https://jobs.example.com/vaga?utm_source=linkedin&utm_medium=social", "https://jobs.example.com/vaga"},
		{"https://jobs.example.com/view?jobId=42&utm_campaign=x", "https://jobs.example.com/view?jobId=42"},
		{"https://jobs.example.com/view?b=2&a=1", "https://jobs.example.com/view?a=1&b=2"}, // stable order
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			u, err := ParseURL(tt.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if u.String() != tt.want {
				t.Errorf("String() = %q, want %q", u.String(), tt.want)
			}
		})
	}
}

func TestParseURL_SameJobDifferentLinks(t *testing.T) {
	a, _ := ParseURL("https://Jobs.example.com/vaga/123?utm_source=x#top")
	b, _ := ParseURL("https://jobs.example.com/vaga/123")
	if a != b {
		t.Errorf("%q and %q should be the same job URL", a, b)
	}
}

func TestParseURL_Invalid(t *testing.T) {
	for _, in := range []string{"", "   ", "jobs.example.com/vaga", "ftp://example.com/vaga", "https://", "mailto:rh@example.com", "https://exa mple.com"} {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseURL(in); !errors.Is(err, ErrInvalidURL) {
				t.Errorf("ParseURL(%q) error = %v, want ErrInvalidURL", in, err)
			}
		})
	}
}

func TestNewDescription(t *testing.T) {
	d, err := NewDescription("  Vaga de desenvolvedor Go.\n ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.String() != "Vaga de desenvolvedor Go." {
		t.Errorf("String() = %q, want trimmed text", d.String())
	}

	if _, err := NewDescription(" \n\t "); !errors.Is(err, ErrEmptyDescription) {
		t.Errorf("blank description error = %v, want ErrEmptyDescription", err)
	}
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewID_IsRandomUUIDv4(t *testing.T) {
	a, b := NewID(), NewID()
	if !uuidV4.MatchString(string(a)) {
		t.Errorf("NewID() = %q, want a UUID v4", a)
	}
	if a == b {
		t.Error("two NewID() calls returned the same value")
	}
}

func TestNewPosting(t *testing.T) {
	u, _ := ParseURL("https://jobs.example.com/vaga/123")
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

	p := NewPosting(u, "  Desenvolvedor Go ", " Acme ", now)

	if !uuidV4.MatchString(string(p.ID())) {
		t.Errorf("ID() = %q, want a UUID v4", p.ID())
	}
	if p.URL() != u || p.Title() != "Desenvolvedor Go" || p.Company() != "Acme" || !p.CreatedAt().Equal(now) {
		t.Errorf("got %q %q %q %v", p.URL(), p.Title(), p.Company(), p.CreatedAt())
	}
}

func TestRestorePosting_RequiresValidURL(t *testing.T) {
	now := time.Now()
	p, err := RestorePosting("6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f", "https://jobs.example.com/vaga/1", "Dev", "Acme", now)
	if err != nil || p.URL().String() != "https://jobs.example.com/vaga/1" {
		t.Fatalf("RestorePosting = %v, %v", p, err)
	}
	if _, err := RestorePosting("6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f", "not a url", "", "", now); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("error = %v, want ErrInvalidURL", err)
	}
	if _, err := RestorePosting("", "https://jobs.example.com/vaga/1", "", "", now); err == nil || !strings.Contains(err.Error(), "id") {
		t.Errorf("empty id: error = %v, want an id error", err)
	}
}

func TestParseID(t *testing.T) {
	valid := string(NewID())
	if id, err := ParseID(valid); err != nil || string(id) != valid {
		t.Errorf("ParseID(%q) = %q, %v", valid, id, err)
	}
	if id, err := ParseID("6F1C3E1A-0000-4000-8000-00000000000A"); err != nil || id != "6f1c3e1a-0000-4000-8000-00000000000a" {
		t.Errorf("upper case: got %q, %v; want the lower-case form", id, err)
	}
	for _, bad := range []string{"", "42", "not-a-uuid", "6f1c3e1a-0000-4000-8000-00000000000g", "6f1c3e1a00004000800000000000000a"} {
		if _, err := ParseID(bad); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseID(%q) err = %v, want ErrInvalidID", bad, err)
		}
	}
}
