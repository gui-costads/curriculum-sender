package resume

import (
	"context"
	"errors"
)

var (
	// ErrNotFound means the Owner has not saved any resume yet.
	ErrNotFound = errors.New("resume not found")
	// ErrVersionConflict means a version with the same number already exists
	// (e.g. two saves at the same time both computed the same next number).
	ErrVersionConflict = errors.New("resume version already exists")
)

// Repository is a port: the domain states what it needs, and adapters
// (Postgres, in-memory) implement it. In Go a type implements an interface
// implicitly, just by having the methods — no "implements" keyword.
type Repository interface {
	// Latest returns the active (highest-numbered) Version, or ErrNotFound.
	Latest(ctx context.Context) (Version, error)
	// Save stores a new Version, or returns ErrVersionConflict if its number
	// is taken. Versions are never updated.
	Save(ctx context.Context, v Version) error
}
