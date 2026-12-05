// Package resume holds the Resume model: the Owner's own description of
// their career, which is the single source of truth for every TailoredResume.
package resume

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Validation errors. They are sentinel values so callers (and tests) can
// check them with errors.Is, even after they are wrapped with context.
var (
	ErrNameRequired            = errors.New("name is required")
	ErrNoExperienceOrEducation = errors.New("at least one experience or education is required")
	ErrCompanyRequired         = errors.New("company is required")
	ErrRoleRequired            = errors.New("role is required")
	ErrEndBeforeStart          = errors.New("end date is before start date")
	ErrInstitutionRequired     = errors.New("institution is required")
	ErrDegreeRequired          = errors.New("degree is required")
)

// Resume is the content of a resume. Fields grow as the rules that need them
// are implemented (YAGNI).
type Resume struct {
	Name        string
	Experiences []Experience
	Education   []Education
}

// Experience is one job in the Owner's career.
type Experience struct {
	Company    string
	Role       string
	Period     Period
	Highlights []string
}

// Education is one degree or course.
type Education struct {
	Institution string
	Degree      string
}

// Period is the time span of an Experience. A nil End means the job is current.
type Period struct {
	Start YearMonth
	End   *YearMonth
}

// IsCurrent reports whether the period has no end date.
func (p Period) IsCurrent() bool { return p.End == nil }

// Validate checks every rule and returns all violations joined together,
// so the Owner can fix the whole resume in one go instead of one error at a time.
func (r Resume) Validate() error {
	var errs []error

	if isBlank(r.Name) {
		errs = append(errs, ErrNameRequired)
	}
	if len(r.Experiences) == 0 && len(r.Education) == 0 {
		errs = append(errs, ErrNoExperienceOrEducation)
	}
	for i, e := range r.Experiences {
		if isBlank(e.Company) {
			errs = append(errs, fmt.Errorf("experience %d: %w", i, ErrCompanyRequired))
		}
		if isBlank(e.Role) {
			errs = append(errs, fmt.Errorf("experience %d: %w", i, ErrRoleRequired))
		}
		if !e.Period.IsCurrent() && e.Period.End.Before(e.Period.Start) {
			errs = append(errs, fmt.Errorf("experience %d: %w", i, ErrEndBeforeStart))
		}
	}
	for i, ed := range r.Education {
		if isBlank(ed.Institution) {
			errs = append(errs, fmt.Errorf("education %d: %w", i, ErrInstitutionRequired))
		}
		if isBlank(ed.Degree) {
			errs = append(errs, fmt.Errorf("education %d: %w", i, ErrDegreeRequired))
		}
	}

	return errors.Join(errs...) // nil when errs is empty
}

// clone returns a deep copy: new backing arrays for every slice and a new
// value for every pointer, so the copy shares no memory with r.
func (r Resume) clone() Resume {
	c := r
	c.Experiences = make([]Experience, len(r.Experiences))
	for i, e := range r.Experiences {
		e.Highlights = slices.Clone(e.Highlights)
		if e.Period.End != nil {
			end := *e.Period.End
			e.Period.End = &end
		}
		c.Experiences[i] = e
	}
	c.Education = slices.Clone(r.Education) // Education has no slices or pointers inside
	return c
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
