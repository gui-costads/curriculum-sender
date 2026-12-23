package resume

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits of one addition, counted in characters: a skill is a name and a
// highlight is a sentence or two.
const (
	MaxAddedSkill     = 100
	MaxAddedHighlight = 500
)

var (
	ErrNothingToAdd       = ruleViolation("nothing new to add to the resume")
	ErrBlankHighlight     = ruleViolation("highlight cannot be blank")
	ErrAdditionTooLong    = ruleViolation(fmt.Sprintf("a skill has at most %d characters and a highlight %d", MaxAddedSkill, MaxAddedHighlight))
	ErrExperienceNotFound = ruleViolation("experience not found in the current resume")
)

// ExperienceRef names an experience by what identifies it to a person. An
// index would silently point to another one if the resume was edited since.
type ExperienceRef struct {
	Company string
	Role    string
	Start   YearMonth
}

// Ref is the reference to this experience.
func (e Experience) Ref() ExperienceRef {
	return ExperienceRef{Company: e.Company, Role: e.Role, Start: e.Period.Start}
}

// Additions are facts the Owner confirmed, to be appended to the Resume.
// They only add: nothing written before is changed or removed.
type Additions struct {
	Skills     []string
	Highlights []AddedHighlight
}

type AddedHighlight struct {
	Experience ExperienceRef
	Text       string
}

// ApplyTo returns a copy of r with the additions at the end of their lists.
// What r already says is skipped, so confirming twice adds once; when that
// leaves nothing, it is ErrNothingToAdd (no point in an identical version).
func (a Additions) ApplyTo(r Resume) (Resume, error) {
	out := r.clone()
	added := false
	for _, s := range a.Skills {
		s = strings.TrimSpace(s)
		switch {
		case s == "":
			return Resume{}, ErrBlankSkill
		case utf8.RuneCountInString(s) > MaxAddedSkill:
			return Resume{}, ErrAdditionTooLong
		case ContainsText(out.Skills, s):
			continue
		}
		out.Skills = append(out.Skills, s)
		added = true
	}
	for _, h := range a.Highlights {
		text := strings.TrimSpace(h.Text)
		switch {
		case text == "":
			return Resume{}, ErrBlankHighlight
		case utf8.RuneCountInString(text) > MaxAddedHighlight:
			return Resume{}, ErrAdditionTooLong
		}
		i := slices.IndexFunc(out.Experiences, func(e Experience) bool { return e.Ref() == h.Experience })
		if i < 0 {
			return Resume{}, fmt.Errorf("%w: %s, %s", ErrExperienceNotFound, h.Experience.Company, h.Experience.Role)
		}
		e := &out.Experiences[i] // a pointer: a copy would lose the append
		if ContainsText(e.Highlights, text) {
			continue
		}
		e.Highlights = append(e.Highlights, text)
		added = true
	}
	if !added {
		return Resume{}, ErrNothingToAdd
	}
	return out, nil
}

// ContainsText reports whether list has s, in any case.
func ContainsText(list []string, s string) bool {
	return slices.ContainsFunc(list, func(have string) bool {
		return strings.EqualFold(strings.TrimSpace(have), s)
	})
}
