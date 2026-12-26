// Package owner identifies whose data is being read or written. Every
// Resume, JobPosting and anything generated from them belongs to one Owner.
package owner

import (
	"context"
	"errors"
	"strings"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
)

var (
	// ErrInvalidID: the text is not an Owner's ID.
	ErrInvalidID = errors.New("invalid owner ID")
	// ErrMissing: something tried to reach an Owner's data with nobody
	// identified. It is a bug in the caller, never a normal situation.
	ErrMissing = errors.New("no owner identified")
)

// ID identifies an Owner (a UUID).
type ID string

func NewID() ID { return ID(ident.NewUUID()) }

func ParseID(s string) (ID, error) {
	s = strings.ToLower(s)
	if !ident.IsUUID(s) {
		return "", ErrInvalidID
	}
	return ID(s), nil
}

// contextKey is unexported, so no other package can write this value by
// accident or read it without FromContext.
type contextKey struct{}

// NewContext returns a context that acts as the given Owner. Only the edge
// that identifies the person (the HTTP layer) calls it; everything below
// just passes ctx along, so no use case can pick another Owner by mistake.
func NewContext(ctx context.Context, id ID) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// FromContext returns the Owner ctx acts as, or ErrMissing: there is no
// default Owner.
func FromContext(ctx context.Context) (ID, error) {
	id, _ := ctx.Value(contextKey{}).(ID)
	if id == "" {
		return "", ErrMissing
	}
	return id, nil
}
