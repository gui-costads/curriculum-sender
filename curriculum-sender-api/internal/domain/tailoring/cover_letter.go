package tailoring

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// maxParagraphs keeps a cover letter a letter: a few short paragraphs.
const maxParagraphs = 6

// CoverLetterID identifies a CoverLetter (a random UUID: a TailoredResume
// may have several, the latest is the current one).
type CoverLetterID string

// Paragraph is one paragraph of a CoverLetter and the highlights of the
// ResumeVersion it draws on. A paragraph with no source states no facts
// (greeting, interest in the job, closing): its numbers may only come from
// the resume's headline and summary.
type Paragraph struct {
	Text    string
	Sources []HighlightRef
}

// Section is the list of the resume a highlight is in.
type Section int

const (
	InExperiences Section = iota // the zero value: every ref made before projects existed
	InProjects
)

// String is the section's name in the resume JSON, used in violations.
func (s Section) String() string {
	if s == InProjects {
		return "projects"
	}
	return "experiences"
}

// HighlightRef points at highlight number Highlight of the entry number
// Entry (an experience or a project) of the ResumeVersion. Positions are
// safe: a ResumeVersion never changes.
type HighlightRef struct {
	Section          Section
	Entry, Highlight int
}

// LetterResult is what a CoverLetterWriter returns.
type LetterResult struct {
	Paragraphs []Paragraph
	// Languages as short codes, as in Result: they decide which job words
	// the letter may use (a translation may use the job's words).
	JobLanguage    string
	ResumeLanguage string
	Usage          usage.Usage
}

func (r LetterResult) Translation() Translation {
	return translationOf(r.JobLanguage, r.ResumeLanguage)
}

// CoverLetter is a letter for one JobPosting, written only from the facts
// of the ResumeVersion its TailoredResume used. Immutable; the constructor
// runs DetectLetterFabrication, so a fabricated letter cannot exist.
type CoverLetter struct {
	id         CoverLetterID
	tailoredID ID
	paragraphs []Paragraph
	createdAt  time.Time
	usage      usage.Usage
}

// ErrWrongResumeVersion means the caller passed a ResumeVersion other than
// the one the TailoredResume used — a bug, not something the LLM can fix.
var ErrWrongResumeVersion = errors.New("resume version differs from the tailored resume's")

// NewCoverLetter checks the letter against the TailoredResume's ResumeVersion
// and JobDescription; the posting gives the title and company the letter may
// name.
func NewCoverLetter(t TailoredResume, posting job.Posting, version resume.Version, r LetterResult, now time.Time) (CoverLetter, error) {
	if version.Number() != t.ResumeVersion() {
		return CoverLetter{}, fmt.Errorf("%w: got %d, want %d", ErrWrongResumeVersion, version.Number(), t.ResumeVersion())
	}
	if err := DetectLetterFabrication(version.Content(), t.JobDescription().String(), posting.Title(), posting.Company(), r.Paragraphs, r.Translation()); err != nil {
		return CoverLetter{}, err
	}
	return CoverLetter{
		id:         CoverLetterID(ident.NewUUID()),
		tailoredID: t.ID(),
		paragraphs: cloneParagraphs(r.Paragraphs),
		createdAt:  now,
		usage:      r.Usage,
	}, nil
}

// RestoreCoverLetter rebuilds a stored CoverLetter without checking it again
// (it was checked when created and never changes).
func RestoreCoverLetter(id, tailoredID string, paragraphs []Paragraph, createdAt time.Time, u usage.Usage) (CoverLetter, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(tailoredID) == "" || len(paragraphs) == 0 {
		return CoverLetter{}, fmt.Errorf("%w: cover letter without id or paragraphs", ErrCorruptRecord)
	}
	return CoverLetter{id: CoverLetterID(id), tailoredID: ID(tailoredID), paragraphs: cloneParagraphs(paragraphs), createdAt: createdAt, usage: u}, nil
}

func (c CoverLetter) ID() CoverLetterID       { return c.id }
func (c CoverLetter) TailoredResumeID() ID    { return c.tailoredID }
func (c CoverLetter) Paragraphs() []Paragraph { return cloneParagraphs(c.paragraphs) }
func (c CoverLetter) CreatedAt() time.Time    { return c.createdAt }

// Usage returns what writing it consumed; ok is false when unknown.
func (c CoverLetter) Usage() (u usage.Usage, ok bool) { return c.usage, c.usage != usage.Usage{} }

func cloneParagraphs(ps []Paragraph) []Paragraph {
	out := make([]Paragraph, len(ps))
	for i, p := range ps {
		out[i] = Paragraph{Text: p.Text, Sources: slices.Clone(p.Sources)} // keeps [] as [] and nil as nil
	}
	return out
}

// DetectLetterFabrication returns every violation in a cover letter, joined,
// or nil. The rules are the TailoredResume's, applied to paragraphs:
//
//   - every source points at a highlight that exists (rule 2);
//   - a number in a paragraph is in its sources, or in the resume's headline
//     or summary (rule 3);
//   - links, e-mails and job terms only as the resume has them (rule 7).
//
// The job title and the company may be named — a letter is addressed to
// them — but only as the exact phrases: the title cannot bring its words in
// one by one ("Kotlin Developer" names the job; "I write Kotlin" is a claim).
func DetectLetterFabrication(base resume.Resume, jobText, title, company string, paragraphs []Paragraph, tr Translation) error {
	d := &detector{}
	switch {
	case len(paragraphs) == 0:
		d.add("paragraphs", ErrStructureChanged, "the letter has no paragraph")
	case len(paragraphs) > maxParagraphs:
		d.add("paragraphs", ErrStructureChanged, "at most %d paragraphs, got %d", maxParagraphs, len(paragraphs))
	}
	free := newFreeTextRules(base, jobText, tr)
	general := []string{base.Headline, base.Summary}
	addressed := phrases(title, company)
	for i, p := range paragraphs {
		path := fmt.Sprintf("paragraphs[%d]", i)
		if strings.TrimSpace(p.Text) == "" {
			d.add(path, ErrStructureChanged, "empty paragraph")
			continue
		}
		allowed := append([]string(nil), general...)
		for j, s := range p.Sources {
			text, ok := highlightAt(base, s)
			if !ok {
				d.add(fmt.Sprintf("%s.sources[%d]", path, j), ErrHighlightWithoutSource, "%s[%d].highlights[%d] does not exist in the resume", s.Section, s.Entry, s.Highlight)
				continue
			}
			allowed = append(allowed, text)
		}
		d.numbersFrom(path, p.Text, numbersIn(allowed...), "the cited highlights or the resume's headline and summary")
		// Links on the text as written: blanking "Example" must not hide
		// hr@example.org.
		d.checkLinks(path, p.Text, free)
		d.checkTerms(path, without(p.Text, addressed), free, true)
	}
	return errors.Join(d.errs...)
}

func highlightAt(r resume.Resume, s HighlightRef) (string, bool) {
	var hs []string
	switch {
	case s.Entry < 0:
		return "", false
	case s.Section == InExperiences && s.Entry < len(r.Experiences):
		hs = r.Experiences[s.Entry].Highlights
	case s.Section == InProjects && s.Entry < len(r.Projects):
		hs = r.Projects[s.Entry].Highlights
	}
	if s.Highlight < 0 || s.Highlight >= len(hs) {
		return "", false
	}
	return hs[s.Highlight], true
}

// phrases matches any of the given phrases, whole and in any case.
func phrases(ps ...string) *regexp.Regexp {
	var alts []string
	for _, p := range ps {
		if p = strings.TrimSpace(p); p != "" {
			alts = append(alts, regexp.QuoteMeta(p))
		}
	}
	if len(alts) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)` + strings.Join(alts, "|"))
}

// without blanks out the phrases, keeping the rest of the sentence (and so
// what counts as a sentence start) as it was.
func without(text string, re *regexp.Regexp) string {
	if re == nil {
		return text
	}
	return re.ReplaceAllStringFunc(text, func(m string) string { return strings.Repeat(" ", len(m)) })
}
