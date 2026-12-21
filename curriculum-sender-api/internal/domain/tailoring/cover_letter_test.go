package tailoring

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

const letterJob = `Example is hiring a Kotlin Backend Developer.
At Example you will write Kotlin and Go services on AWS.
Send questions to hr@example.org.`

// letter is a legitimate cover letter for letterJob, written from base:
// it names the job and the company, and every fact comes from a cited
// highlight or from the resume's headline and summary.
func letter() []Paragraph {
	return []Paragraph{
		{Text: "I am applying for the Kotlin Backend Developer position at Example. I have been a backend developer since 2019."},
		{Text: "At Analytical Engines I built a Go payment API serving 1,200 requests per second and cut report time by 40% with PostgreSQL views.",
			Sources: []HighlightRef{{Experience: 0, Highlight: 0}, {Experience: 0, Highlight: 1}}},
		{Text: "I would be glad to bring this experience to Example."},
	}
}

func TestDetectLetterFabrication_LegitimateLetterPasses(t *testing.T) {
	if err := DetectLetterFabrication(base(t), letterJob, "Kotlin Backend Developer", "Example", letter(), SameLanguage); err != nil {
		t.Errorf("legitimate letter rejected: %v", err)
	}
}

func TestDetectLetterFabrication_Violations(t *testing.T) {
	tests := []struct {
		name   string
		change func(p []Paragraph) []Paragraph
		kind   error
		where  string
	}{
		{"number not in the cited highlights", func(p []Paragraph) []Paragraph {
			p[1] = Paragraph{Text: "I mentored 3 developers and cut report time by 40%.", Sources: []HighlightRef{{0, 2}}}
			return p
		}, ErrNumberNotInSource, "paragraphs[1]"},
		{"number with no source at all", func(p []Paragraph) []Paragraph {
			p[0].Text = "I have 7 years of experience."
			return p
		}, ErrNumberNotInSource, "paragraphs[0]"},
		{"experience that does not exist", func(p []Paragraph) []Paragraph {
			p[1].Sources = []HighlightRef{{Experience: 5, Highlight: 0}}
			return p
		}, ErrHighlightWithoutSource, "paragraphs[1].sources[0]"},
		{"highlight that does not exist", func(p []Paragraph) []Paragraph {
			p[1].Sources = append(p[1].Sources, HighlightRef{Experience: 1, Highlight: 9})
			return p
		}, ErrHighlightWithoutSource, "paragraphs[1].sources[2]"},
		{"link from the job", func(p []Paragraph) []Paragraph {
			p[2].Text = "Write to me through hr@example.org."
			return p
		}, ErrLinkNotInResume, "paragraphs[2]"},
		{"skill from the job, outside the job title", func(p []Paragraph) []Paragraph {
			p[2].Text = "I have also used Kotlin in production."
			return p
		}, ErrTermNotInResume, "paragraphs[2]"},
		{"technical term from the job", func(p []Paragraph) []Paragraph {
			p[2].Text = "I deploy everything on AWS."
			return p
		}, ErrTermNotInResume, "paragraphs[2]"},
		{"empty paragraph", func(p []Paragraph) []Paragraph {
			p[2].Text = "   "
			return p
		}, ErrStructureChanged, "paragraphs[2]"},
		{"no paragraph", func([]Paragraph) []Paragraph { return nil }, ErrStructureChanged, "paragraphs"},
		{"too many paragraphs", func(p []Paragraph) []Paragraph {
			for len(p) < 7 {
				p = append(p, Paragraph{Text: "More."})
			}
			return p
		}, ErrStructureChanged, "paragraphs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := DetectLetterFabrication(base(t), letterJob, "Kotlin Backend Developer", "Example", tt.change(letter()), SameLanguage)
			if !errors.Is(err, tt.kind) || !errors.Is(err, ErrFabrication) {
				t.Fatalf("err = %v, want %v (and ErrFabrication)", err, tt.kind)
			}
			if !strings.Contains(err.Error(), tt.where+":") {
				t.Errorf("err = %q, want it to point at %s", err, tt.where)
			}
		})
	}
}

// The company and the job title are written by a third party too: only the
// exact phrases are allowed, so the title cannot smuggle its words in.
func TestDetectLetterFabrication_TitleAndCompanyOnlyAsWholePhrases(t *testing.T) {
	p := []Paragraph{{Text: "I am applying for the Kotlin Backend Developer role at Example, where Kotlin matters."}}
	err := DetectLetterFabrication(base(t), letterJob, "Kotlin Backend Developer", "Example", p, SameLanguage)
	if !errors.Is(err, ErrTermNotInResume) || strings.Count(err.Error(), "Kotlin") != 1 {
		t.Errorf("err = %v, want only the loose \"Kotlin\" rejected", err)
	}
	// Case does not matter for the phrase: titles get rewritten in sentences.
	p = []Paragraph{{Text: "I would like to apply for the kotlin backend developer opening at EXAMPLE."}}
	if err := DetectLetterFabrication(base(t), letterJob, "Kotlin Backend Developer", "Example", p, SameLanguage); err != nil {
		t.Errorf("title in another case rejected: %v", err)
	}
}

func TestDetectLetterFabrication_ReportsEveryViolation(t *testing.T) {
	p := letter()
	p[0].Text = "I have 7 years with Kotlin." // number + term
	p[1].Sources = []HighlightRef{{Experience: 9, Highlight: 0}}
	err := DetectLetterFabrication(base(t), letterJob, "Backend Developer", "Example", p, SameLanguage)
	for _, kind := range []error{ErrNumberNotInSource, ErrTermNotInResume, ErrHighlightWithoutSource} {
		if !errors.Is(err, kind) {
			t.Errorf("err = %v, want it to include %v", err, kind)
		}
	}
}

func letterFixtures(t *testing.T) (TailoredResume, job.Posting, resume.Version) {
	t.Helper()
	u, err := job.ParseURL("https://jobs.example.com/77")
	if err != nil {
		t.Fatal(err)
	}
	posting := job.NewPosting(u, "Kotlin Backend Developer", "Example", time.Now())
	version, err := resume.FirstVersion(base(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tr, err := RestoreTailoredResume("6f1c3e1a-0000-4000-8000-0000000000a1", string(posting.ID()), version.Number(), letterJob, tailored(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tr, posting, version
}

func TestNewCoverLetter_KeepsWhatWasUsed(t *testing.T) {
	tr, posting, version := letterFixtures(t)
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	used := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 3000, OutputTokens: 600, CostMicroUSD: 600, CostKnown: true}

	cl, err := NewCoverLetter(tr, posting, version, LetterResult{Paragraphs: letter(), Usage: used}, now)
	if err != nil {
		t.Fatalf("NewCoverLetter: %v", err)
	}
	if cl.ID() == "" || cl.TailoredResumeID() != tr.ID() || !cl.CreatedAt().Equal(now) || len(cl.Paragraphs()) != 3 {
		t.Errorf("cover letter = %+v", cl)
	}
	if u, ok := cl.Usage(); !ok || u != used {
		t.Errorf("usage = %+v, %v", u, ok)
	}
	// The caller's slice is copied: changing it later changes nothing.
	ps := cl.Paragraphs()
	ps[0].Text = "changed"
	if cl.Paragraphs()[0].Text == "changed" {
		t.Error("Paragraphs exposes the internal slice")
	}
}

func TestNewCoverLetter_RejectsFabrication(t *testing.T) {
	tr, posting, version := letterFixtures(t)
	p := letter()
	p[2].Text = "I have also used Kotlin in production."
	if _, err := NewCoverLetter(tr, posting, version, LetterResult{Paragraphs: p}, time.Now()); !errors.Is(err, ErrFabrication) {
		t.Errorf("err = %v, want ErrFabrication", err)
	}
}

// The letter is checked against the ResumeVersion the tailored resume used,
// and nothing else.
func TestNewCoverLetter_NeedsTheTailoredResumesVersion(t *testing.T) {
	tr, posting, _ := letterFixtures(t)
	other, err := resume.FirstVersion(base(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	other, err = other.Next(base(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewCoverLetter(tr, posting, other, LetterResult{Paragraphs: letter()}, time.Now())
	if err == nil || errors.Is(err, ErrFabrication) {
		t.Errorf("err = %v, want a mismatch error (not Fabrication)", err)
	}
}
