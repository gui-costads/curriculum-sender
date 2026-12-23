// Package application holds the use cases: they orchestrate the domain and
// the ports, with no knowledge of HTTP, SQL or any other technical detail.
package application

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// ResumeService implements the SaveResume and GetResume use cases.
type ResumeService struct {
	repo resume.Repository
	now  func() time.Time
}

// NewResumeService receives its dependencies explicitly (dependency
// injection by constructor). now is a function so tests can freeze time.
func NewResumeService(repo resume.Repository, now func() time.Time) *ResumeService {
	return &ResumeService{repo: repo, now: now}
}

// SaveResume validates the content and stores it as a new Version: version 1
// on the first save, latest+1 afterwards.
func (s *ResumeService) SaveResume(ctx context.Context, content resume.Resume) (resume.Version, error) {
	// Microseconds: the precision Postgres stores, so the saved Version and
	// the one read back later are identical.
	now := s.now().UTC().Truncate(time.Microsecond)

	latest, err := s.repo.Latest(ctx)
	var v resume.Version
	switch {
	case errors.Is(err, resume.ErrNotFound):
		v, err = resume.FirstVersion(content, now)
	case err != nil:
		return resume.Version{}, err
	default:
		v, err = latest.Next(content, now)
	}
	if err != nil {
		return resume.Version{}, err
	}

	if err := s.repo.Save(ctx, v); err != nil {
		return resume.Version{}, err
	}
	return v, nil
}

// AddToResume appends facts the Owner confirmed to the active Version, as a
// new Version. It starts from the active one, not from the one a chat was
// about, so nothing edited meanwhile is lost.
func (s *ResumeService) AddToResume(ctx context.Context, a resume.Additions) (resume.Version, error) {
	latest, err := s.repo.Latest(ctx)
	if err != nil {
		return resume.Version{}, err
	}
	content, err := a.ApplyTo(latest.Content())
	if err != nil {
		return resume.Version{}, err
	}
	return s.SaveResume(ctx, content)
}

// GetResume returns the active Version, or resume.ErrNotFound.
func (s *ResumeService) GetResume(ctx context.Context) (resume.Version, error) {
	return s.repo.Latest(ctx)
}

// GetResumeVersion returns one Version, active or old, or
// resume.ErrVersionNotFound.
// Numbers that cannot exist are answered here, without a query: versions
// start at 1 and the column is a 32-bit integer.
func (s *ResumeService) GetResumeVersion(ctx context.Context, number int) (resume.Version, error) {
	if number < 1 || number > math.MaxInt32 {
		return resume.Version{}, resume.ErrVersionNotFound
	}
	return s.repo.ByNumber(ctx, number)
}
