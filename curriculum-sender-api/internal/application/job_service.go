package application

import (
	"context"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// JobService implements the read use cases ListJobPostings and
// GetJobPosting: the history of jobs sent and their TailoredResumes.
type JobService struct {
	jobs     job.Repository
	tailored tailoring.Repository
}

func NewJobService(jobs job.Repository, tailored tailoring.Repository) *JobService {
	return &JobService{jobs: jobs, tailored: tailored}
}

// JobPostingDetail is a JobPosting with its TailoredResumes, most recent
// first (the first one is the current one).
type JobPostingDetail struct {
	Posting  job.Posting
	Tailored []tailoring.TailoredResume
}

// ListJobPostings returns every JobPosting, most recent first.
func (s *JobService) ListJobPostings(ctx context.Context) ([]job.Posting, error) {
	return s.jobs.List(ctx)
}

// GetJobPosting receives the id as text (it comes from a URL path). A
// malformed id names no posting, so it is reported as job.ErrNotFound — and
// never reaches the database.
func (s *JobService) GetJobPosting(ctx context.Context, rawID string) (JobPostingDetail, error) {
	id, err := job.ParseID(rawID)
	if err != nil {
		return JobPostingDetail{}, job.ErrNotFound
	}
	posting, err := s.jobs.FindByID(ctx, id)
	if err != nil {
		return JobPostingDetail{}, err
	}
	tailored, err := s.tailored.ListByPosting(ctx, posting.ID())
	if err != nil {
		return JobPostingDetail{}, err
	}
	return JobPostingDetail{Posting: posting, Tailored: tailored}, nil
}
