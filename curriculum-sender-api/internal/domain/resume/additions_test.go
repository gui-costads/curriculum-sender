package resume

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func withExperience(t *testing.T) (Resume, ExperienceRef) {
	t.Helper()
	start, err := ParseYearMonth("2025-07")
	if err != nil {
		t.Fatal(err)
	}
	r := Resume{
		Name:   "Ada",
		Skills: []string{"Java"},
		Experiences: []Experience{
			{Company: "Acme", Role: "Dev", Period: Period{Start: start}, Highlights: []string{"Built the API"}},
		},
	}
	return r, ExperienceRef{Company: "Acme", Role: "Dev", Start: start}
}

func TestAdditions_AppendToTheResume(t *testing.T) {
	r, acme := withExperience(t)
	a := Additions{
		Skills:     []string{" Claude Code "},
		Highlights: []AddedHighlight{{Experience: acme, Text: " Used Claude Code to write tests "}},
	}

	got, err := a.ApplyTo(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Java", "Claude Code"}; !reflect.DeepEqual(got.Skills, want) {
		t.Errorf("skills = %q, want %q", got.Skills, want)
	}
	if want := []string{"Built the API", "Used Claude Code to write tests"}; !reflect.DeepEqual(got.Experiences[0].Highlights, want) {
		t.Errorf("highlights = %q, want %q", got.Experiences[0].Highlights, want)
	}
	// The original is untouched: versions are immutable.
	if len(r.Skills) != 1 || len(r.Experiences[0].Highlights) != 1 {
		t.Errorf("the original changed: %+v", r)
	}
}

// What the resume already says is skipped, so confirming twice adds once.
func TestAdditions_SkipWhatIsAlreadyThere(t *testing.T) {
	r, acme := withExperience(t)

	got, err := Additions{Skills: []string{"java", "Go", "go"}}.ApplyTo(r)
	if err != nil || !reflect.DeepEqual(got.Skills, []string{"Java", "Go"}) {
		t.Errorf("skills = %q, %v", got.Skills, err)
	}

	_, err = Additions{Skills: []string{"JAVA"}, Highlights: []AddedHighlight{{acme, "built the api"}}}.ApplyTo(r)
	if !errors.Is(err, ErrNothingToAdd) {
		t.Errorf("err = %v, want ErrNothingToAdd", err)
	}
}

func TestAdditions_Invalid(t *testing.T) {
	r, acme := withExperience(t)
	other := acme
	other.Role = "Tech Lead"
	tests := map[string]struct {
		a    Additions
		want error
	}{
		"nothing":            {Additions{}, ErrNothingToAdd},
		"blank skill":        {Additions{Skills: []string{" "}}, ErrBlankSkill},
		"blank highlight":    {Additions{Highlights: []AddedHighlight{{acme, " "}}}, ErrBlankHighlight},
		"unknown experience": {Additions{Highlights: []AddedHighlight{{other, "x"}}}, ErrExperienceNotFound},
		"long skill":         {Additions{Skills: []string{strings.Repeat("a", MaxAddedSkill+1)}}, ErrAdditionTooLong},
		"long highlight":     {Additions{Highlights: []AddedHighlight{{acme, strings.Repeat("a", MaxAddedHighlight+1)}}}, ErrAdditionTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := tt.a.ApplyTo(r); !errors.Is(err, tt.want) || !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want %v (an ErrInvalid)", err, tt.want)
			}
		})
	}
}
