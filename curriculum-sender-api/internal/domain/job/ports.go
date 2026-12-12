package job

import (
	"context"
	"errors"
)

var (
	// ErrNotFound means no JobPosting matches.
	ErrNotFound = errors.New("job posting not found")
	// ErrURLConflict means another JobPosting already has this URL (e.g. the
	// same link sent twice at the same moment).
	ErrURLConflict = errors.New("a job posting with this URL already exists")
	// ErrUnreadable means the job's page could not be read automatically
	// (blocked, login wall, page built by JavaScript, timeout...). The Owner
	// should send the job's text pasted instead.
	ErrUnreadable = errors.New("could not read the job from the link; paste the job text instead")
)

// Repository stores JobPostings.
type Repository interface {
	// FindByURL returns the posting with this (normalized) URL, or ErrNotFound.
	FindByURL(ctx context.Context, u URL) (Posting, error)
	// FindByID returns the posting with this id, or ErrNotFound.
	FindByID(ctx context.Context, id ID) (Posting, error)
	// List returns every posting, most recent first.
	List(ctx context.Context) ([]Posting, error)
	Save(ctx context.Context, p Posting) error
}

// Fetcher reads a job's text from its link. It returns ErrUnreadable (wrapped,
// with the reason) when the page does not yield a usable JobDescription.
type Fetcher interface {
	Fetch(ctx context.Context, u URL) (Description, error)
}
