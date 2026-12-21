//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

func TestIgnoredTermsRepository(t *testing.T) {
	ctx := context.Background()
	repo := NewIgnoredTermsRepository(newTestDB(t))
	list := func(terms ...string) tailoring.IgnoredTerms {
		l, err := tailoring.NewIgnoredTerms(terms)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	read := func() []string {
		got, err := repo.Get(ctx)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		return got.Terms()
	}

	if got := read(); len(got) != 0 {
		t.Errorf("never saved: Get = %v, want an empty list", got)
	}

	if err := repo.Save(ctx, list("Linkedin", "Estapar")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, want := read(), []string{"Estapar", "Linkedin"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %v, want %v", got, want)
	}

	// Save replaces the whole list: what is left out is no longer ignored.
	if err := repo.Save(ctx, list("Facebook")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, want := read(), []string{"Facebook"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the second Save, Get = %v, want %v", got, want)
	}
}
