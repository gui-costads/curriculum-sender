package tailoring

import (
	"context"
	"errors"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// ErrTailorFailed means the Tailor could not produce a result (refusal,
// truncated or unparseable answer). It is not Fabrication: nothing was
// checked, so there is nothing to tell the LLM on a new attempt.
var ErrTailorFailed = errors.New("could not generate the tailored resume")

// Request is what the Tailor needs to rewrite a resume for a job.
type Request struct {
	Resume resume.Resume
	Job    job.Description
	// Guidance is what the Owner answered before tailoring; often none.
	Guidance []Guidance
	// Violations is nil on the first attempt. On the new attempt it is the
	// DetectFabrication error, whose message lists each violation with its
	// field path — feedback for the LLM.
	Violations error
}

// Tailor is the ResumeTailor port: it rewrites the resume for the job.
// Implemented with Claude in infrastructure/llm; its output is never trusted
// before NewTailoredResume checks it.
type Tailor interface {
	// The Result has the Usage even with an error, if there was an answer to
	// pay for. The same goes for every other port of the LLM.
	Tailor(ctx context.Context, req Request) (Result, error)
}

// Repository stores TailoredResumes.
type Repository interface {
	Save(ctx context.Context, t TailoredResume) error
	// ListByPosting returns the posting's TailoredResumes, most recent first
	// (the first one is the current one); empty when there is none.
	ListByPosting(ctx context.Context, postingID job.ID) ([]TailoredResume, error)
}

// ErrLetterFailed means the CoverLetterWriter could not produce a letter
// (refusal, truncated or unparseable answer): nothing to retry with.
var ErrLetterFailed = errors.New("could not write the cover letter")

// LetterRequest is what the CoverLetterWriter needs: the ResumeVersion's
// content (the only source of facts), the job and who the letter is for.
type LetterRequest struct {
	Resume   resume.Resume
	Job      job.Description
	JobTitle string
	Company  string
	// Violations is nil on the first attempt; on the new attempt, the
	// DetectLetterFabrication error (feedback for the LLM).
	Violations error
}

// CoverLetterWriter writes a cover letter from the resume. Implemented with
// Claude; its output is never trusted before NewCoverLetter checks it.
type CoverLetterWriter interface {
	WriteCoverLetter(ctx context.Context, req LetterRequest) (LetterResult, error)
}

// CoverLetterRepository stores CoverLetters.
type CoverLetterRepository interface {
	Save(ctx context.Context, c CoverLetter) error
	// LatestByTailoredResumes returns the most recent letter of each given
	// TailoredResume that has one, keyed by its ID.
	LatestByTailoredResumes(ctx context.Context, ids []ID) (map[ID]CoverLetter, error)
}

// ErrNotFound means the JobPosting has no TailoredResume with that id.
var ErrNotFound = errors.New("tailored resume not found")
