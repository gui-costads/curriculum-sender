package owner

import (
	"context"
	"errors"
	"testing"
)

func TestParseID(t *testing.T) {
	id := NewID()
	if got, err := ParseID(string(id)); err != nil || got != id {
		t.Errorf("ParseID(%q) = %q, %v", id, got, err)
	}
	for _, bad := range []string{"", "1", "' OR true --"} {
		if _, err := ParseID(bad); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseID(%q) error = %v, want ErrInvalidID", bad, err)
		}
	}
}

func TestContext(t *testing.T) {
	id := NewID()
	if got, err := FromContext(NewContext(context.Background(), id)); err != nil || got != id {
		t.Errorf("FromContext = %q, %v; want %q", got, err, id)
	}
}

// Fail closed: with nobody identified there is no "default" Owner.
func TestFromContext_WithoutOwner(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"none":  context.Background(),
		"empty": NewContext(context.Background(), ""),
	} {
		if _, err := FromContext(ctx); !errors.Is(err, ErrMissing) {
			t.Errorf("%s: error = %v, want ErrMissing", name, err)
		}
	}
}
