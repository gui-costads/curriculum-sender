package tailoring

import (
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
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
}

// Translation says whether the job is in another language than the resume.
// An unknown language counts as the same one: the strict rule applies.
func (r Result) Translation() Translation {
	jobLang := strings.ToLower(strings.TrimSpace(r.JobLanguage))
	resumeLang := strings.ToLower(strings.TrimSpace(r.ResumeLanguage))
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
	content        Content
	createdAt      time.Time
}

// NewTailoredResume checks the result against the ResumeVersion it came from
// and keeps a snapshot of the JobDescription that was used.
func NewTailoredResume(posting job.Posting, version resume.Version, desc job.Description, r Result, now time.Time) (TailoredResume, error) {
	if err := DetectFabrication(version.Content(), r.Content, r.Translation()); err != nil {
		return TailoredResume{}, err
	}
	return TailoredResume{
		id:             ID(ident.NewUUID()),
		postingID:      posting.ID(),
		resumeVersion:  version.Number(),
		jobDescription: desc,
		content:        r.Content,
		createdAt:      now,
	}, nil
}

func (t TailoredResume) ID() ID                          { return t.id }
func (t TailoredResume) PostingID() job.ID               { return t.postingID }
func (t TailoredResume) ResumeVersion() int              { return t.resumeVersion }
func (t TailoredResume) JobDescription() job.Description { return t.jobDescription }
func (t TailoredResume) Content() Content                { return t.content }
func (t TailoredResume) CreatedAt() time.Time            { return t.createdAt }
