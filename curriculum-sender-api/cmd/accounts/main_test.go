package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
)

type fakeService struct {
	calls     []string
	unclaimed bool
	err       error
}

func (f *fakeService) Invite(_ context.Context, email string, existing bool) (application.Invited, error) {
	call := "invite " + email
	if existing {
		call += " existing"
	}
	f.calls = append(f.calls, call)
	return application.Invited{Token: "TOKEN", ExpiresAt: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC), UnclaimedData: f.unclaimed}, f.err
}

func (f *fakeService) Disable(_ context.Context, email string) error {
	f.calls = append(f.calls, "disable "+email)
	return f.err
}

func (f *fakeService) Enable(_ context.Context, email string) error {
	f.calls = append(f.calls, "enable "+email)
	return f.err
}

func (f *fakeService) SetMonthlyLimit(_ context.Context, email, dollars string) error {
	f.calls = append(f.calls, "limit "+email+" "+dollars)
	return f.err
}

func (f *fakeService) Recover(_ context.Context, email string, reset bool) (application.Recovering, error) {
	call := "recover " + email
	if reset {
		call += " reset"
	}
	f.calls = append(f.calls, call)
	return application.Recovering{Token: "TOKEN"}, f.err
}

func TestExecute(t *testing.T) {
	tests := []struct{ args, call, out string }{
		{"invite ada@x.com", "invite ada@x.com", "https://cv.example.com/convite#TOKEN"},
		{"invite --existing-data ada@x.com", "invite ada@x.com existing", "/convite#TOKEN"},
		{"limit ada@x.com 2.50", "limit ada@x.com 2.50", "US$ 2.50"},
		{"recover ada@x.com", "recover ada@x.com", "https://cv.example.com/recuperar#TOKEN"},
		{"recover --reset-second-factor ada@x.com", "recover ada@x.com reset", "segundo fator"},
		{"disable ada@x.com", "disable ada@x.com", "desativada"},
		{"enable ada@x.com", "enable ada@x.com", "ativada"},
	}
	for _, tt := range tests {
		f, out := &fakeService{}, &bytes.Buffer{}
		if err := execute(context.Background(), strings.Fields(tt.args), f, "https://cv.example.com", out); err != nil {
			t.Errorf("%s: %v", tt.args, err)
		}
		if len(f.calls) != 1 || f.calls[0] != tt.call || !strings.Contains(out.String(), tt.out) {
			t.Errorf("%s: calls %v, output %q", tt.args, f.calls, out)
		}
	}
}

// A misplaced option must not be ignored: it decides who receives the data.
func TestExecute_WrongUsageDoesNothing(t *testing.T) {
	for _, args := range []string{"", "invite", "remove ada@x.com", "invite ada@x.com --existing-data", "invite a@x.com b@x.com", "disable --existing-data a@x.com", "limit a@x.com", "limit a@x.com 1 2", "disable a@x.com 5", "limit a@x.com -1 --x", "recover", "recover a@x.com --reset-second-factor", "invite --reset-second-factor a@x.com"} {
		f := &fakeService{}
		if err := execute(context.Background(), strings.Fields(args), f, "https://x.com", &bytes.Buffer{}); !errors.Is(err, errUsage) || len(f.calls) != 0 {
			t.Errorf("%q: error = %v, calls = %v", args, err, f.calls)
		}
	}
}

func TestExecute_WarnsAboutUnclaimedData(t *testing.T) {
	out := &bytes.Buffer{}
	if err := execute(context.Background(), []string{"invite", "a@x.com"}, &fakeService{unclaimed: true}, "https://x.com", out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--existing-data") {
		t.Errorf("no warning in %q", out)
	}
}

func TestExecute_NoLinkOnError(t *testing.T) {
	out := &bytes.Buffer{}
	err := execute(context.Background(), []string{"invite", "a@x.com"}, &fakeService{err: account.ErrEmailTaken}, "https://x.com", out)
	if !errors.Is(err, account.ErrEmailTaken) || out.Len() != 0 {
		t.Errorf("error = %v, output = %q", err, out)
	}
}

func TestPublicURL(t *testing.T) {
	for in, want := range map[string]string{
		"": "http://localhost:8080", "https://cv.example.com/": "https://cv.example.com", "http://127.0.0.1:4200": "http://127.0.0.1:4200",
	} {
		if got, err := publicURL(in); err != nil || got != want {
			t.Errorf("publicURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	// Without HTTPS the invitation and the password would travel in the open.
	for _, bad := range []string{"http://cv.example.com", "cv.example.com", "ftp://x.com", "https://x.com/app", "https://x.com?a=1", "https://u:p@x.com", "https://"} {
		if got, err := publicURL(bad); err == nil {
			t.Errorf("publicURL(%q) = %q, want an error", bad, got)
		}
	}
}

// It needs no database: it runs before the API starts for the first time.
func TestRun_NewKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	out := &bytes.Buffer{}
	if err := run([]string{"new-key"}, out); err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(out.String(), "SECOND_FACTOR_KEY=")
	key, _, _ := strings.Cut(rest, "\n")
	if _, err := secretbox.New(key); !found || err != nil {
		t.Errorf("output does not have a key that works: %v", err)
	}
}
