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
	// Violations is nil on the first attempt. On the new attempt it is the
	// DetectFabrication error, whose message lists each violation with its
	// field path — feedback for the LLM.
	Violations error
}

// Tailor is the ResumeTailor port: it rewrites the resume for the job.
// Implemented with Claude in infrastructure/llm; its output is never trusted
// before NewTailoredResume checks it.
type Tailor interface {
	Tailor(ctx context.Context, req Request) (Result, error)
}

// Repository stores TailoredResumes.
type Repository interface {
	Save(ctx context.Context, t TailoredResume) error
	// ListByPosting returns the posting's TailoredResumes, most recent first
	// (the first one is the current one); empty when there is none.
	ListByPosting(ctx context.Context, postingID job.ID) ([]TailoredResume, error)
}
