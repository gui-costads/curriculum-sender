package resume

import (
	"errors"
	"testing"
	"time"
)

var (
	jan1 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	feb1 = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
)

func TestFirstVersion_IsNumberOne(t *testing.T) {
	v, err := FirstVersion(validResume(t), jan1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.Number() != 1 {
		t.Errorf("Number() = %d, want 1", v.Number())
	}
	if !v.CreatedAt().Equal(jan1) {
		t.Errorf("CreatedAt() = %v, want %v", v.CreatedAt(), jan1)
	}
	if v.Content().Name != "Ada Lovelace" {
		t.Errorf("Content().Name = %q, want %q", v.Content().Name, "Ada Lovelace")
	}
}

func TestVersion_Next_IncrementsNumber(t *testing.T) {
	v1, _ := FirstVersion(validResume(t), jan1)

	updated := validResume(t)
	updated.Name = "Ada King"
	v2, err := v1.Next(updated, feb1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if v2.Number() != 2 {
		t.Errorf("Number() = %d, want 2", v2.Number())
	}
	if v2.Content().Name != "Ada King" {
		t.Errorf("v2 Content().Name = %q, want %q", v2.Content().Name, "Ada King")
	}
	if v1.Content().Name != "Ada Lovelace" {
		t.Errorf("v1 changed after Next: Name = %q", v1.Content().Name)
	}
}

func TestVersion_RejectsInvalidContent(t *testing.T) {
	invalid := validResume(t)
	invalid.Name = ""

	if _, err := FirstVersion(invalid, jan1); !errors.Is(err, ErrNameRequired) {
		t.Errorf("FirstVersion error = %v, want ErrNameRequired", err)
	}

	v1, _ := FirstVersion(validResume(t), jan1)
	if _, err := v1.Next(invalid, feb1); !errors.Is(err, ErrNameRequired) {
		t.Errorf("Next error = %v, want ErrNameRequired", err)
	}
}

// Copying a struct in Go copies slice *headers*, not their elements, so both
// copies would point at the same array. These tests guard against that.
func TestVersion_IsImmutable(t *testing.T) {
	t.Run("changing the input after creation", func(t *testing.T) {
		input := validResume(t)
		v, _ := FirstVersion(input, jan1)

		input.Experiences[0].Company = "Changed"
		input.Experiences[0].Highlights[0] = "Changed"
		end := mustYM(t, "2030-01")
		*input.Experiences[0].Period.End = end

		assertOriginalExperience(t, v)
	})

	t.Run("changing the returned content", func(t *testing.T) {
		v, _ := FirstVersion(validResume(t), jan1)

		got := v.Content()
		got.Experiences[0].Company = "Changed"
		got.Experiences[0].Highlights[0] = "Changed"
		got.Education[0].Degree = "Changed"
		*got.Experiences[0].Period.End = mustYM(t, "2030-01")

		assertOriginalExperience(t, v)
		if v.Content().Education[0].Degree != "BSc Computer Science" {
			t.Errorf("education changed through Content()")
		}
	})
}

func assertOriginalExperience(t *testing.T, v Version) {
	t.Helper()
	e := v.Content().Experiences[0]
	if e.Company != "Analytical Engines Ltd" {
		t.Errorf("Company = %q, want original", e.Company)
	}
	if e.Highlights[0] != "Built the payment API in Go" {
		t.Errorf("Highlight = %q, want original", e.Highlights[0])
	}
	if e.Period.End.String() != "2024-06" {
		t.Errorf("End = %s, want 2024-06", e.Period.End)
	}
}

func TestRestoreVersion_RejectsNumberBelowOne(t *testing.T) {
	if _, err := RestoreVersion(0, validResume(t), jan1); !errors.Is(err, ErrInvalidVersionNumber) {
		t.Errorf("RestoreVersion(0) error = %v, want ErrInvalidVersionNumber", err)
	}
}
