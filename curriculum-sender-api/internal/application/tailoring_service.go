package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// maxAttempts is the first try plus the single new attempt allowed when the
// result has Fabrication (see CLAUDE.md).
const maxAttempts = 2

// TailoringService implements the TailorResumeForJob use case.
type TailoringService struct {
	resumes  resume.Repository
	jobs     job.Repository
	fetcher  job.Fetcher
	tailor   tailoring.Tailor
	tailored tailoring.Repository
	now      func() time.Time
}

func NewTailoringService(
	resumes resume.Repository,
	jobs job.Repository,
	fetcher job.Fetcher,
	tailor tailoring.Tailor,
	tailored tailoring.Repository,
	now func() time.Time,
) *TailoringService {
	return &TailoringService{resumes: resumes, jobs: jobs, fetcher: fetcher, tailor: tailor, tailored: tailored, now: now}
}

// TailorInput is the job link plus, optionally, the job text pasted by the
// Owner (used when the link cannot be read).
type TailorInput struct {
	URL         string
	Description string
	Guidance    []tailoring.Guidance // the Owner's answers, if asked
}

// TailorOutput is the JobPosting (new or reused) and the new TailoredResume.
type TailorOutput struct {
	Posting  job.Posting
	Tailored tailoring.TailoredResume
}

// TailorResumeForJob gets the JobDescription, tailors the active ResumeVersion
// for it and saves the result. Nothing is saved unless a TailoredResume
// without Fabrication was produced.
func (s *TailoringService) TailorResumeForJob(ctx context.Context, in TailorInput) (TailorOutput, error) {
	if err := tailoring.ValidateGuidance(in.Guidance); err != nil {
		return TailorOutput{}, err
	}
	u, err := job.ParseURL(in.URL)
	if err != nil {
		return TailorOutput{}, err
	}
	desc, err := describeJob(ctx, s.fetcher, u, in.Description)
	if err != nil {
		return TailorOutput{}, err
	}
	version, err := s.resumes.Latest(ctx)
	if err != nil {
		return TailorOutput{}, fmt.Errorf("loading the active resume: %w", err)
	}
	existing, err := s.jobs.FindByURL(ctx, u)
	isNew := errors.Is(err, job.ErrNotFound)
	if err != nil && !isNew {
		return TailorOutput{}, fmt.Errorf("looking up the job posting: %w", err)
	}

	now := s.now().UTC().Truncate(time.Microsecond) // the precision Postgres stores
	req := tailoring.Request{Resume: version.Content(), Job: desc, Guidance: in.Guidance}
	var spent usage.Usage // every attempt is paid for, the rejected one too
	for attempt := 1; ; attempt++ {
		result, err := s.tailor.Tailor(ctx, req)
		if err != nil {
			return TailorOutput{}, err
		}
		spent = spent.Add(result.Usage)
		result.Usage = spent

		posting := existing
		if isNew {
			// Title and company come from the LLM; an existing posting keeps
			// its identity untouched.
			posting = job.NewPosting(u, result.JobTitle, result.Company, now)
		}

		tr, err := tailoring.NewTailoredResume(posting, version, desc, in.Guidance, result, now)
		if errors.Is(err, tailoring.ErrFabrication) && attempt < maxAttempts {
			req.Violations = err // tell the LLM exactly what to fix
			continue
		}
		if err != nil {
			return TailorOutput{}, err
		}

		// Two saves without a transaction: if the second fails, the posting
		// stays with no tailored resume and is simply reused next time.
		if isNew {
			if err := s.jobs.Save(ctx, posting); err != nil {
				return TailorOutput{}, fmt.Errorf("saving the job posting: %w", err)
			}
		}
		if err := s.tailored.Save(ctx, tr); err != nil {
			return TailorOutput{}, fmt.Errorf("saving the tailored resume: %w", err)
		}
		return TailorOutput{Posting: posting, Tailored: tr}, nil
	}
}

// describeJob prefers the text pasted by the Owner; without it, the link is
// read. A blank paste counts as no paste.
func describeJob(ctx context.Context, fetcher job.Fetcher, u job.URL, pasted string) (job.Description, error) {
	if strings.TrimSpace(pasted) != "" {
		return job.NewDescription(pasted)
	}
	return fetcher.Fetch(ctx, u)
}
