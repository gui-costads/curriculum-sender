package tailoring

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// ID identifies a TailoredResume (a random UUID: a JobPosting has 1..N).
type ID string

// Result is what a Tailor returns: the tailored content plus what the LLM
// read from the job in the same call (title, company, languages).
type Result struct {
	Content  Content
	JobTitle string
	Company  string
	// Languages as short codes ("pt", "en"). They decide whether roles and
	// degrees may be translated (fabrication rule 1).
	JobLanguage    string
	ResumeLanguage string
	// What the call(s) consumed; the use case sums the attempts.
	Usage usage.Usage
}

// Translation says whether the job is in another language than the resume.
// An unknown language counts as the same one: the strict rule applies.
func (r Result) Translation() Translation { return translationOf(r.JobLanguage, r.ResumeLanguage) }

func translationOf(jobLanguage, resumeLanguage string) Translation {
	jobLang := strings.ToLower(strings.TrimSpace(jobLanguage))
	resumeLang := strings.ToLower(strings.TrimSpace(resumeLanguage))
	if jobLang == "" || resumeLang == "" || jobLang == resumeLang {
		return SameLanguage
	}
	return Translated
}

// TailoredResume is a ResumeVersion rewritten for one JobPosting. It is
// immutable, and it cannot exist with fabricated content: the constructor is
// the only way to build one, and it runs DetectFabrication.
type TailoredResume struct {
	id             ID
	postingID      job.ID
	resumeVersion  int
	jobDescription job.Description
	guidance       []Guidance // the Owner's answers used, if any
	content        Content
	createdAt      time.Time
	usage          usage.Usage // zero: not recorded (saved before it existed)
}

// NewTailoredResume checks the result against the ResumeVersion it came from
// and keeps a snapshot of the JobDescription and the Guidance that were used.
func NewTailoredResume(posting job.Posting, version resume.Version, desc job.Description, guidance []Guidance, r Result, now time.Time) (TailoredResume, error) {
	if err := DetectFabrication(version.Content(), untrustedText(desc, guidance), r.Content, r.Translation()); err != nil {
		return TailoredResume{}, err
	}
	return TailoredResume{
		id:             ID(ident.NewUUID()),
		postingID:      posting.ID(),
		resumeVersion:  version.Number(),
		jobDescription: desc,
		guidance:       guidance,
		content:        r.Content,
		createdAt:      now,
		usage:          r.Usage,
	}, nil
}

// ErrCorruptRecord means a stored TailoredResume is missing data it always
// has when created — a storage problem, not a business rule.
var ErrCorruptRecord = errors.New("corrupt tailored resume record")

// RestoreTailoredResume rebuilds a TailoredResume read from storage. It does
// not run DetectFabrication again: the content was checked when it was
// created and is immutable since (and the check would need the ResumeVersion).
func RestoreTailoredResume(id, postingID string, resumeVersion int, jobDescription string, content Content, createdAt time.Time) (TailoredResume, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(postingID) == "" {
		return TailoredResume{}, fmt.Errorf("%w: empty id", ErrCorruptRecord)
	}
	desc, err := job.NewDescription(jobDescription)
	if err != nil {
		return TailoredResume{}, fmt.Errorf("%w: %w", ErrCorruptRecord, err)
	}
	return TailoredResume{
		id:             ID(id),
		postingID:      job.ID(postingID),
		resumeVersion:  resumeVersion,
		jobDescription: desc,
		content:        content,
		createdAt:      createdAt,
	}, nil
}

func (t TailoredResume) ID() ID                          { return t.id }
func (t TailoredResume) PostingID() job.ID               { return t.postingID }
func (t TailoredResume) ResumeVersion() int              { return t.resumeVersion }
func (t TailoredResume) JobDescription() job.Description { return t.jobDescription }
func (t TailoredResume) Content() Content                { return t.content }
func (t TailoredResume) Guidance() []Guidance            { return t.guidance }
func (t TailoredResume) CreatedAt() time.Time            { return t.createdAt }

// Usage returns what generating it consumed; ok is false when it was saved
// before usage was recorded.
func (t TailoredResume) Usage() (u usage.Usage, ok bool) { return t.usage, t.usage != usage.Usage{} }

// WithGuidance returns a copy with the stored guidance, for repositories
// restoring a record (like WithUsage).
func (t TailoredResume) WithGuidance(g []Guidance) TailoredResume {
	t.guidance = g
	return t
}

// WithUsage returns a copy with the stored usage, for repositories
// restoring a record. The receiver is a copy (value receiver), so the
// original stays as it was.
func (t TailoredResume) WithUsage(u usage.Usage) TailoredResume {
	t.usage = u
	return t
}
