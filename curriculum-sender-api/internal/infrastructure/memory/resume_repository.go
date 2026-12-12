// Package memory has in-memory adapters. They follow the same contract as the
// Postgres ones and are used as test doubles for the application and HTTP
// layers (one shared fake instead of a hand-written copy per package — DRY).
package memory

import (
	"context"
	"sync"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// ResumeRepository implements resume.Repository with a map.
type ResumeRepository struct {
	mu       sync.Mutex // HTTP handlers run concurrently, so access is guarded
	versions map[int]resume.Version
	latest   int
}

func NewResumeRepository() *ResumeRepository {
	return &ResumeRepository{versions: map[int]resume.Version{}}
}

func (r *ResumeRepository) Latest(_ context.Context) (resume.Version, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.latest == 0 {
		return resume.Version{}, resume.ErrNotFound
	}
	return r.versions[r.latest], nil
}

func (r *ResumeRepository) Save(_ context.Context, v resume.Version) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.versions[v.Number()]; taken {
		return resume.ErrVersionConflict
	}
	r.versions[v.Number()] = v
	r.latest = max(r.latest, v.Number())
	return nil
}

func (r *ResumeRepository) ByNumber(_ context.Context, number int) (resume.Version, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.versions[number]
	if !ok {
		return resume.Version{}, resume.ErrVersionNotFound
	}
	return v, nil
}

// Compile-time check that the type satisfies the port.
var _ resume.Repository = (*ResumeRepository)(nil)
