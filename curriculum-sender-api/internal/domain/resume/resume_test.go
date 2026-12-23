package resume

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func mustYM(t *testing.T, s string) YearMonth {
	t.Helper()
	ym, err := ParseYearMonth(s)
	if err != nil {
		t.Fatalf("invalid test date %q: %v", s, err)
	}
	return ym
}

// validResume returns a Resume that passes every rule; each test breaks one rule.
func validResume(t *testing.T) Resume {
	t.Helper()
	return Resume{
		Name:     "Ada Lovelace",
		Headline: "Backend Developer",
		Summary:  "Backend developer focused on Go.",
		Contact: Contact{
			Email:    "ada@example.com",
			Location: "London",
			Links:    []Link{{Label: "GitHub", URL: "https://github.com/ada"}},
		},
		Skills: []string{"Go", "PostgreSQL"},
		Experiences: []Experience{{
			Company:    "Analytical Engines Ltd",
			Role:       "Backend Developer",
			Period:     Period{Start: mustYM(t, "2022-01"), End: mustYM(t, "2024-06")},
			Highlights: []string{"Built the payment API in Go"},
		}},
		Education: []Education{{
			Institution: "University of London",
			Degree:      "BSc Computer Science",
			Period:      Period{Start: mustYM(t, "2018-02"), End: mustYM(t, "2021-12")},
		}},
		Certifications: []Certification{{Name: "AWS Developer", Issuer: "AWS", Date: mustYM(t, "2023-05")}},
		Languages:      []Language{{Name: "English", Level: "Native"}},
	}
}

func TestResume_Validate_ValidResume(t *testing.T) {
	if err := validResume(t).Validate(); err != nil {
		t.Fatalf("expected valid resume, got %v", err)
	}
}

func TestResume_Validate_CurrentJobHasNoEnd(t *testing.T) {
	r := validResume(t)
	r.Experiences[0].Period.End = YearMonth{}

	if err := r.Validate(); err != nil {
		t.Fatalf("current job (no end date) should be valid, got %v", err)
	}
	if !r.Experiences[0].Period.IsCurrent() {
		t.Error("IsCurrent() = false, want true when End is zero")
	}
}

func TestResume_Validate_OptionalFieldsCanBeEmpty(t *testing.T) {
	r := Resume{
		Name:      "Ada Lovelace",
		Education: []Education{{Institution: "University of London", Degree: "BSc"}},
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("resume with only required fields should be valid, got %v", err)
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
		{"experience without start date", func(r *Resume, t *testing.T) {
			r.Experiences[0].Period.Start = YearMonth{}
		}, ErrStartDateRequired},
		{"experience ends before it starts", func(r *Resume, t *testing.T) {
			r.Experiences[0].Period = Period{Start: mustYM(t, "2024-06"), End: mustYM(t, "2022-01")}
		}, ErrEndBeforeStart},
		{"education without institution", func(r *Resume, t *testing.T) { r.Education[0].Institution = "" }, ErrInstitutionRequired},
		{"education without degree", func(r *Resume, t *testing.T) { r.Education[0].Degree = "" }, ErrDegreeRequired},
		{"education ends before it starts", func(r *Resume, t *testing.T) {
			r.Education[0].Period = Period{Start: mustYM(t, "2021-12"), End: mustYM(t, "2018-02")}
		}, ErrEndBeforeStart},
		{"certification without name", func(r *Resume, t *testing.T) { r.Certifications[0].Name = "" }, ErrCertificationNameRequired},
		{"blank skill", func(r *Resume, t *testing.T) { r.Skills = append(r.Skills, " ") }, ErrBlankSkill},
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

// Adapters (e.g. HTTP) only need to know "this is a broken business rule",
// not the list of every rule, so every rule error also matches ErrInvalid.
func TestRuleErrors_AllMatchErrInvalid(t *testing.T) {
	r := validResume(t)
	r.Name = ""
	r.Skills = []string{""}

	if err := r.Validate(); !errors.Is(err, ErrInvalid) {
		t.Errorf("Validate() error = %v, want it to match ErrInvalid", err)
	}
	if _, err := ParseYearMonth("bad"); !errors.Is(err, ErrInvalid) {
		t.Errorf("ParseYearMonth error = %v, want it to match ErrInvalid", err)
	}
	if errors.Is(ErrNameRequired, ErrCompanyRequired) {
		t.Error("distinct rule errors must not match each other")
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

func TestValidate_ProjectNeedsAName(t *testing.T) {
	r := Resume{
		Name:      "Ada",
		Education: []Education{{Institution: "USP", Degree: "BSc"}},
		Projects:  []Project{{Name: "Engine"}, {Name: " ", Highlights: []string{"x"}}},
	}
	if err := r.Validate(); !errors.Is(err, ErrProjectNameRequired) || !strings.Contains(err.Error(), "project 1") {
		t.Errorf("err = %v, want ErrProjectNameRequired for project 1", err)
	}
	r.Projects = r.Projects[:1]
	if err := r.Validate(); err != nil {
		t.Errorf("a project with only a name should be valid: %v", err)
	}
}

func TestVersion_DoesNotShareProjects(t *testing.T) {
	r := Resume{
		Name:      "Ada",
		Education: []Education{{Institution: "USP", Degree: "BSc"}},
		Projects:  []Project{{Name: "Engine", Highlights: []string{"Built it"}}},
	}
	v, err := FirstVersion(r, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r.Projects[0].Highlights[0] = "changed"
	if got := v.Content().Projects[0].Highlights[0]; got != "Built it" {
		t.Errorf("the version changed with the original: %q", got)
	}
}
