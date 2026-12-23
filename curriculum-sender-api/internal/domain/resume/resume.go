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
	ErrNameRequired              = ruleViolation("name is required")
	ErrNoExperienceOrEducation   = ruleViolation("at least one experience or education is required")
	ErrCompanyRequired           = ruleViolation("company is required")
	ErrRoleRequired              = ruleViolation("role is required")
	ErrStartDateRequired         = ruleViolation("start date is required")
	ErrEndBeforeStart            = ruleViolation("end date is before start date")
	ErrInstitutionRequired       = ruleViolation("institution is required")
	ErrDegreeRequired            = ruleViolation("degree is required")
	ErrCertificationNameRequired = ruleViolation("certification name is required")
	ErrProjectNameRequired       = ruleViolation("project name is required")
	ErrBlankSkill                = ruleViolation("skill cannot be blank")
)

// Resume is the content of a resume, mirroring the JSON schema in CLAUDE.md.
type Resume struct {
	Name           string
	Headline       string
	Summary        string
	Contact        Contact
	Skills         []string
	Experiences    []Experience
	Projects       []Project
	Education      []Education
	Certifications []Certification
	Languages      []Language
}

type Contact struct {
	Email    string
	Phone    string
	Location string
	Links    []Link
}

type Link struct {
	Label string
	URL   string
}

// Experience is one job in the Owner's career.
type Experience struct {
	Company    string
	Role       string
	Period     Period
	Highlights []string
}

// Project is something the Owner built outside the listed jobs. It has no
// dates or role: its highlights say what was done, its link lets a reader check.
type Project struct {
	Name       string
	URL        string // optional
	Highlights []string
}

// Education is one degree or course. Its dates are optional.
type Education struct {
	Institution string
	Degree      string
	Period      Period
}

type Certification struct {
	Name   string
	Issuer string
	Date   YearMonth // optional: zero value means "not informed"
}

type Language struct {
	Name  string
	Level string
}

// Period is a time span. A zero End means "ongoing" (e.g. the current job).
type Period struct {
	Start YearMonth
	End   YearMonth
}

// IsCurrent reports whether the period has no end date.
func (p Period) IsCurrent() bool { return p.End.IsZero() }

// endsBeforeStart is true only when both dates exist and End < Start.
func (p Period) endsBeforeStart() bool {
	return !p.Start.IsZero() && !p.End.IsZero() && p.End.Before(p.Start)
}

// Validate checks every rule and returns all violations joined together,
// so the Owner can fix the whole resume in one go instead of one error at a time.
func (r Resume) Validate() error {
	var errs []error
	add := func(format string, i int, err error) {
		errs = append(errs, fmt.Errorf(format+": %w", i, err))
	}

	if isBlank(r.Name) {
		errs = append(errs, ErrNameRequired)
	}
	if len(r.Experiences) == 0 && len(r.Education) == 0 {
		errs = append(errs, ErrNoExperienceOrEducation)
	}
	for i, s := range r.Skills {
		if isBlank(s) {
			add("skill %d", i, ErrBlankSkill)
		}
	}
	for i, e := range r.Experiences {
		if isBlank(e.Company) {
			add("experience %d", i, ErrCompanyRequired)
		}
		if isBlank(e.Role) {
			add("experience %d", i, ErrRoleRequired)
		}
		if e.Period.Start.IsZero() {
			add("experience %d", i, ErrStartDateRequired)
		}
		if e.Period.endsBeforeStart() {
			add("experience %d", i, ErrEndBeforeStart)
		}
	}
	for i, p := range r.Projects {
		if isBlank(p.Name) {
			add("project %d", i, ErrProjectNameRequired)
		}
	}
	for i, ed := range r.Education {
		if isBlank(ed.Institution) {
			add("education %d", i, ErrInstitutionRequired)
		}
		if isBlank(ed.Degree) {
			add("education %d", i, ErrDegreeRequired)
		}
		if ed.Period.endsBeforeStart() {
			add("education %d", i, ErrEndBeforeStart)
		}
	}
	for i, c := range r.Certifications {
		if isBlank(c.Name) {
			add("certification %d", i, ErrCertificationNameRequired)
		}
	}

	return errors.Join(errs...) // nil when errs is empty
}

// clone returns a deep copy: every slice gets a new backing array, so the
// copy shares no memory with r. (There are no pointers to copy: optional
// dates use the YearMonth zero value instead of nil.)
func (r Resume) clone() Resume {
	c := r
	c.Contact.Links = slices.Clone(r.Contact.Links)
	c.Skills = slices.Clone(r.Skills)
	c.Experiences = slices.Clone(r.Experiences)
	for i := range c.Experiences {
		c.Experiences[i].Highlights = slices.Clone(r.Experiences[i].Highlights)
	}
	c.Projects = slices.Clone(r.Projects)
	for i := range c.Projects {
		c.Projects[i].Highlights = slices.Clone(r.Projects[i].Highlights)
	}
	c.Education = slices.Clone(r.Education)
	c.Certifications = slices.Clone(r.Certifications)
	c.Languages = slices.Clone(r.Languages)
	return c
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
