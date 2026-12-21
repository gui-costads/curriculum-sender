package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// CoverLetterService implements the WriteCoverLetter use case: on demand,
// from one TailoredResume of a JobPosting.
type CoverLetterService struct {
	jobs     job.Repository
	tailored tailoring.Repository
	resumes  resume.Repository
	writer   tailoring.CoverLetterWriter
	letters  tailoring.CoverLetterRepository
	now      func() time.Time
}

func NewCoverLetterService(
	jobs job.Repository,
	tailored tailoring.Repository,
	resumes resume.Repository,
	writer tailoring.CoverLetterWriter,
	letters tailoring.CoverLetterRepository,
	now func() time.Time,
) *CoverLetterService {
	return &CoverLetterService{jobs: jobs, tailored: tailored, resumes: resumes, writer: writer, letters: letters, now: now}
}

// WriteCoverLetter writes a letter from the facts of the ResumeVersion the
// TailoredResume used, with the job description it was made for. Like the
// tailoring, it tries once more after Fabrication, telling the LLM what to
// fix, and saves nothing unless a letter without Fabrication came out.
func (s *CoverLetterService) WriteCoverLetter(ctx context.Context, rawPostingID, rawTailoredID string) (tailoring.CoverLetter, error) {
	postingID, err := job.ParseID(rawPostingID)
	if err != nil {
		return tailoring.CoverLetter{}, job.ErrNotFound
	}
	posting, err := s.jobs.FindByID(ctx, postingID)
	if err != nil {
		return tailoring.CoverLetter{}, err
	}
	tr, err := s.find(ctx, posting.ID(), rawTailoredID)
	if err != nil {
		return tailoring.CoverLetter{}, err
	}
	version, err := s.resumes.ByNumber(ctx, tr.ResumeVersion())
	if err != nil {
		return tailoring.CoverLetter{}, fmt.Errorf("loading resume version %d: %w", tr.ResumeVersion(), err)
	}

	now := s.now().UTC().Truncate(time.Microsecond) // the precision Postgres stores
	req := tailoring.LetterRequest{Resume: version.Content(), Job: tr.JobDescription(), JobTitle: posting.Title(), Company: posting.Company()}
	var spent usage.Usage // every attempt is paid for
	for attempt := 1; ; attempt++ {
		result, err := s.writer.WriteCoverLetter(ctx, req)
		if err != nil {
			return tailoring.CoverLetter{}, err
		}
		spent = spent.Add(result.Usage)
		result.Usage = spent

		letter, err := tailoring.NewCoverLetter(tr, posting, version, result, now)
		if errors.Is(err, tailoring.ErrFabrication) && attempt < maxAttempts {
			req.Violations = err
			continue
		}
		if err != nil {
			return tailoring.CoverLetter{}, err
		}
		if err := s.letters.Save(ctx, letter); err != nil {
			return tailoring.CoverLetter{}, fmt.Errorf("saving the cover letter: %w", err)
		}
		return letter, nil
	}
}

// find returns the posting's TailoredResume with that id. The id must
// belong to this posting: a letter is always for the job in the address.
func (s *CoverLetterService) find(ctx context.Context, postingID job.ID, rawID string) (tailoring.TailoredResume, error) {
	if !ident.IsUUID(rawID) {
		return tailoring.TailoredResume{}, tailoring.ErrNotFound
	}
	all, err := s.tailored.ListByPosting(ctx, postingID)
	if err != nil {
		return tailoring.TailoredResume{}, err
	}
	for _, t := range all {
		if string(t.ID()) == rawID {
			return t, nil
		}
	}
	return tailoring.TailoredResume{}, tailoring.ErrNotFound
}
