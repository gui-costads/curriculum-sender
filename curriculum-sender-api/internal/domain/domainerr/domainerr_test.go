package domainerr

import (
	"errors"
	"fmt"
	"testing"
)

func TestNew_MatchesItselfAndItsParentOnly(t *testing.T) {
	parent := errors.New("invalid")
	a := New(parent, "a is required")
	b := New(parent, "b is required")
	wrapped := fmt.Errorf("field x: %w", a)

	if !errors.Is(a, a) || !errors.Is(a, parent) {
		t.Error("error must match itself and its parent")
	}
	if errors.Is(a, b) {
		t.Error("two errors of the same kind must not match each other")
	}
	if !errors.Is(wrapped, a) || !errors.Is(wrapped, parent) {
		t.Error("matching must survive wrapping with %w")
	}
	if a.Error() != "a is required" {
		t.Errorf("Error() = %q", a.Error())
	}
}
