package application

import (
	"context"
	"fmt"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// JobService implements the read use cases ListJobPostings and
// GetJobPosting: the history of jobs sent and their TailoredResumes.
type JobService struct {
	jobs     job.Repository
	tailored tailoring.Repository
	resumes  resume.Repository // the ResumeVersions, for each tailored resume's coverage
	ignored  tailoring.IgnoredTermsRepository
	letters  tailoring.CoverLetterRepository
}

func NewJobService(jobs job.Repository, tailored tailoring.Repository, resumes resume.Repository, ignored tailoring.IgnoredTermsRepository, letters tailoring.CoverLetterRepository) *JobService {
	return &JobService{jobs: jobs, tailored: tailored, resumes: resumes, ignored: ignored, letters: letters}
}

// JobPostingDetail is a JobPosting with its TailoredResumes, most recent
// first (the first one is the current one).
type JobPostingDetail struct {
	Posting  job.Posting
	Tailored []tailoring.TailoredResume
	// Coverage of each tailored resume's job terms, by its id. Computed on
	// every read, never stored: it derives from data that is, so a better
	// calculation also applies to old tailored resumes.
	Coverage map[tailoring.ID]tailoring.Coverage
	// Letters is the latest CoverLetter of each tailored resume that has
	// one, by the tailored resume's id.
	Letters map[tailoring.ID]tailoring.CoverLetter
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
	coverage, err := s.coverage(ctx, tailored)
	if err != nil {
		return JobPostingDetail{}, err
	}
	ids := make([]tailoring.ID, len(tailored))
	for i, t := range tailored {
		ids[i] = t.ID()
	}
	letters, err := s.letters.LatestByTailoredResumes(ctx, ids)
	if err != nil {
		return JobPostingDetail{}, err
	}
	return JobPostingDetail{Posting: posting, Tailored: tailored, Coverage: coverage, Letters: letters}, nil
}

// coverage compares each tailored resume with the ResumeVersion it was made
// from. Several tailored resumes often share a version: each is read once.
func (s *JobService) coverage(ctx context.Context, tailored []tailoring.TailoredResume) (map[tailoring.ID]tailoring.Coverage, error) {
	ignored, err := s.ignored.Get(ctx)
	if err != nil {
		return nil, err
	}
	versions := map[int]resume.Resume{}
	out := make(map[tailoring.ID]tailoring.Coverage, len(tailored))
	for _, t := range tailored {
		base, ok := versions[t.ResumeVersion()]
		if !ok {
			v, err := s.resumes.ByNumber(ctx, t.ResumeVersion())
			if err != nil {
				return nil, fmt.Errorf("resume version %d of tailored resume %s: %w", t.ResumeVersion(), t.ID(), err)
			}
			base = v.Content()
			versions[t.ResumeVersion()] = base
		}
		out[t.ID()] = tailoring.NewCoverage(t.JobDescription().String(), base, t.Content(), ignored)
	}
	return out, nil
}

// IgnoredTerms returns the job terms the coverage leaves out.
func (s *JobService) IgnoredTerms(ctx context.Context) (tailoring.IgnoredTerms, error) {
	return s.ignored.Get(ctx)
}

// SaveIgnoredTerms replaces the list and returns it as stored (trimmed,
// without repeats, sorted). An invalid list is not stored.
func (s *JobService) SaveIgnoredTerms(ctx context.Context, raw []string) (tailoring.IgnoredTerms, error) {
	terms, err := tailoring.NewIgnoredTerms(raw)
	if err != nil {
		return tailoring.IgnoredTerms{}, err
	}
	if err := s.ignored.Save(ctx, terms); err != nil {
		return tailoring.IgnoredTerms{}, err
	}
	return terms, nil
}
