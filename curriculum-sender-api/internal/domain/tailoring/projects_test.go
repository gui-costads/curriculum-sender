package tailoring

import (
	"errors"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

const engineURL = "https://github.com/ada/engine"

func withProjects(t *testing.T) (resume.Resume, Content) {
	t.Helper()
	b, c := base(t), tailored(t)
	b.Projects = []resume.Project{
		{Name: "Engine", URL: engineURL, Highlights: []string{"Wrote it with Claude Code", "Covered 80% with tests"}},
		{Name: "Notes"},
	}
	c.Projects = []Project{
		{Name: "Engine", URL: engineURL, Highlights: []Highlight{{Text: "Reached 80% test coverage", Source: 1}}},
		{Name: "Notes"},
	}
	return b, c
}

func TestDetectFabrication_Projects(t *testing.T) {
	b, c := withProjects(t)
	c.Summary += " Built Engine with Claude Code, see " + engineURL
	if err := DetectFabrication(b, "We use Claude Code.", c, SameLanguage); err != nil {
		t.Errorf("legitimate projects rejected: %v", err)
	}

	tests := []struct {
		name   string
		change func(c *Content)
		kind   error
		where  string
	}{
		{"removed", func(c *Content) { c.Projects = c.Projects[:1] }, ErrStructureChanged, "projects"},
		{"invented", func(c *Content) { c.Projects = append(c.Projects, Project{Name: "Shop"}) }, ErrStructureChanged, "projects"},
		{"renamed", func(c *Content) { c.Projects[0].Name = "Big Engine" }, ErrFactChanged, "projects[0].name"},
		{"other link", func(c *Content) { c.Projects[0].URL = "https://evil.example" }, ErrFactChanged, "projects[0].url"},
		{"no source", func(c *Content) { c.Projects[0].Highlights[0].Source = 2 }, ErrHighlightWithoutSource, "projects[0].highlights[0]"},
		{"number from another highlight", func(c *Content) { c.Projects[0].Highlights[0].Source = 0 }, ErrNumberNotInSource, "projects[0].highlights[0]"},
		{"term from the job", func(c *Content) { c.Projects[0].Highlights[0].Text = "Deployed on AWS" }, ErrTermNotInResume, "projects[0].highlights[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := withProjects(t)
			tt.change(&c)
			err := DetectFabrication(b, "We run on AWS.", c, SameLanguage)
			if !errors.Is(err, tt.kind) || !strings.Contains(err.Error(), tt.where) {
				t.Errorf("err = %v, want %v at %s", err, tt.kind, tt.where)
			}
		})
	}
}

// A translated resume may translate roles; a project's name is a name.
func TestDetectFabrication_ProjectNameIsNotTranslated(t *testing.T) {
	b, c := withProjects(t)
	c.Projects[1].Name = "Notas"
	if err := DetectFabrication(b, "", c, Translated); !errors.Is(err, ErrFactChanged) {
		t.Errorf("err = %v, want ErrFactChanged", err)
	}
}

func TestNewCoverage_CountsProjects(t *testing.T) {
	b, c := withProjects(t)
	b.Projects[0].Highlights[0] = "Wrote it with ClaudeCode"
	c.Projects[0].Highlights[0].Text = "Wrote it with ClaudeCode"
	if got := NewCoverage("We use ClaudeCode.", b, c, IgnoredTerms{}); len(got.Used) != 1 {
		t.Errorf("coverage = %+v, want ClaudeCode as used", got)
	}
}

func TestDetectLetterFabrication_CitesProjects(t *testing.T) {
	b, _ := withProjects(t)
	check := func(ref HighlightRef) error {
		p := []Paragraph{{Text: "I covered Engine with 80% of tests.", Sources: []HighlightRef{ref}}}
		return DetectLetterFabrication(b, "", "", "", p, SameLanguage)
	}
	if err := check(HighlightRef{Section: InProjects, Entry: 0, Highlight: 1}); err != nil {
		t.Errorf("cited project rejected: %v", err)
	}
	if err := check(HighlightRef{Section: InProjects, Entry: 1, Highlight: 0}); !errors.Is(err, ErrHighlightWithoutSource) || !strings.Contains(err.Error(), "projects[1].highlights[0]") {
		t.Errorf("err = %v, want ErrHighlightWithoutSource naming the project", err)
	}
}
