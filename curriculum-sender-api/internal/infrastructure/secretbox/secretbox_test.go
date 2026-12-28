package secretbox

import (
	"bytes"
	"errors"
	"testing"
)

func newBox(t *testing.T) *Box {
	t.Helper()
	b, err := New(NewKey())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBox(t *testing.T) {
	b := newBox(t)
	secret := []byte("the shared secret")
	sealed := b.Seal(secret, "ada")
	if bytes.Contains(sealed, secret) || bytes.Equal(sealed, b.Seal(secret, "ada")) {
		t.Error("the secret shows, or equal secrets look equal")
	}
	if got, err := b.Open(sealed, "ada"); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("Open = %q, %v", got, err)
	}
	changed := bytes.Clone(sealed)
	changed[len(changed)-1] ^= 1
	for name, open := range map[string]func() ([]byte, error){
		"moved to someone else": func() ([]byte, error) { return b.Open(sealed, "bia") },
		"changed":               func() ([]byte, error) { return b.Open(changed, "ada") },
		"another key":           func() ([]byte, error) { return newBox(t).Open(sealed, "ada") },
		"cut":                   func() ([]byte, error) { return b.Open(sealed[:5], "ada") },
	} {
		if got, err := open(); !errors.Is(err, ErrCannotOpen) || got != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestNew_RefusesABadKey(t *testing.T) {
	for _, key := range []string{"", "short", "bm90IDMyIGJ5dGVz", NewKey() + "AAAA"} {
		if _, err := New(key); !errors.Is(err, ErrBadKey) || (key != "" && bytes.Contains([]byte(err.Error()), []byte(key))) {
			t.Errorf("a key of %d characters: %v", len(key), err)
		}
	}
}
