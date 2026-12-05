package resume

import (
	"errors"
	"testing"
)

func mustYM(t *testing.T, s string) YearMonth {
	t.Helper()
	ym, err := ParseYearMonth(s)
	if err != nil {
		t.Fatalf("invalid test date %q: %v", s, err)
	}
	return ym
}

func ptr[T any](v T) *T { return &v }

// validResume returns a Resume that passes every rule; each test breaks one rule.
func validResume(t *testing.T) Resume {
	t.Helper()
	return Resume{
		Name: "Ada Lovelace",
		Experiences: []Experience{{
			Company:    "Analytical Engines Ltd",
			Role:       "Backend Developer",
			Period:     Period{Start: mustYM(t, "2022-01"), End: ptr(mustYM(t, "2024-06"))},
			Highlights: []string{"Built the payment API in Go"},
		}},
		Education: []Education{{
			Institution: "University of London",
			Degree:      "BSc Computer Science",
		}},
	}
}

func TestResume_Validate_ValidResume(t *testing.T) {
	if err := validResume(t).Validate(); err != nil {
		t.Fatalf("expected valid resume, got %v", err)
	}
}

func TestResume_Validate_CurrentJobHasNoEnd(t *testing.T) {
	r := validResume(t)
	r.Experiences[0].Period.End = nil

	if err := r.Validate(); err != nil {
		t.Fatalf("current job (no end date) should be valid, got %v", err)
	}
	if !r.Experiences[0].Period.IsCurrent() {
		t.Error("IsCurrent() = false, want true when End is nil")
	}
}

func TestResume_Validate_OnlyEducationIsEnough(t *testing.T) {
	r := validResume(t)
	r.Experiences = nil

	if err := r.Validate(); err != nil {
		t.Fatalf("resume with only education should be valid, got %v", err)
	}
}

func TestResume_Validate_Violations(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(r *Resume, t *testing.T)
		want   error
	}{
		{"blank name", func(r *Resume, t *testing.T) { r.Name = "   " }, ErrNameRequired},
		{"no experience and no education", func(r *Resume, t *testing.T) {
			r.Experiences, r.Education = nil, nil
		}, ErrNoExperienceOrEducation},
		{"experience without company", func(r *Resume, t *testing.T) { r.Experiences[0].Company = "" }, ErrCompanyRequired},
		{"experience without role", func(r *Resume, t *testing.T) { r.Experiences[0].Role = "" }, ErrRoleRequired},
		{"experience ends before it starts", func(r *Resume, t *testing.T) {
			r.Experiences[0].Period = Period{Start: mustYM(t, "2024-06"), End: ptr(mustYM(t, "2022-01"))}
		}, ErrEndBeforeStart},
		{"education without institution", func(r *Resume, t *testing.T) { r.Education[0].Institution = "" }, ErrInstitutionRequired},
		{"education without degree", func(r *Resume, t *testing.T) { r.Education[0].Degree = "" }, ErrDegreeRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validResume(t)
			tt.mutate(&r, t)

			err := r.Validate()
			if !errors.Is(err, tt.want) {
				t.Errorf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestResume_Validate_ReportsAllViolationsAtOnce(t *testing.T) {
	r := validResume(t)
	r.Name = ""
	r.Experiences[0].Role = ""

	err := r.Validate()
	for _, want := range []error{ErrNameRequired, ErrRoleRequired} {
		if !errors.Is(err, want) {
			t.Errorf("Validate() error = %v, want it to include %v", err, want)
		}
	}
}
