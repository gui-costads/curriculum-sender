//go:build integration

// Integration tests: they need a real Postgres. They only compile with the
// "integration" build tag, so `go test ./...` stays fast and DB-free:
//
//	DATABASE_URL_TEST=postgres://... go test -tags=integration ./...
package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

func sample(t *testing.T, name string) resume.Resume {
	t.Helper()
	start, _ := resume.ParseYearMonth("2022-01")
	return resume.Resume{
		Name:   name,
		Skills: []string{"Go", "PostgreSQL"},
		Experiences: []resume.Experience{{
			Company: "Analytical Engines", Role: "Backend Developer",
			Period:     resume.Period{Start: start},
			Highlights: []string{"Built the API"},
		}},
	}
}

// Postgres stores timestamps with microsecond precision.
var savedAt = time.Date(2026, 12, 5, 10, 30, 15, 123456000, time.UTC)

func TestResumeRepository_LatestWhenEmpty(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))

	if _, err := repo.Latest(context.Background()); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestResumeRepository_SaveAndLatest(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))
	ctx := context.Background()

	v1, _ := resume.FirstVersion(sample(t, "Ada"), savedAt)
	v2, _ := v1.Next(sample(t, "Ada King"), savedAt.Add(time.Hour))
	for _, v := range []resume.Version{v1, v2} {
		if err := repo.Save(ctx, v); err != nil {
			t.Fatalf("saving version %d: %v", v.Number(), err)
		}
	}

	got, err := repo.Latest(ctx)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if got.Number() != 2 || !got.CreatedAt().Equal(v2.CreatedAt()) {
		t.Errorf("got version %d at %v, want 2 at %v", got.Number(), got.CreatedAt(), v2.CreatedAt())
	}
	if !reflect.DeepEqual(got.Content(), v2.Content()) {
		t.Errorf("content changed in the database:\n got  %+v\n want %+v", got.Content(), v2.Content())
	}
}

func TestResumeRepository_DuplicateNumberIsConflict(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))
	ctx := context.Background()
	v1, _ := resume.FirstVersion(sample(t, "Ada"), savedAt)

	if err := repo.Save(ctx, v1); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := repo.Save(ctx, v1); !errors.Is(err, resume.ErrVersionConflict) {
		t.Errorf("error = %v, want ErrVersionConflict", err)
	}
}

func TestResumeRepository_ByNumber(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))
	ctx := context.Background()
	v1, _ := resume.FirstVersion(sample(t, "Ada"), savedAt)
	v2, _ := v1.Next(sample(t, "Ada King"), savedAt.Add(time.Hour))
	for _, v := range []resume.Version{v1, v2} {
		if err := repo.Save(ctx, v); err != nil {
			t.Fatalf("saving version %d: %v", v.Number(), err)
		}
	}

	got, err := repo.ByNumber(ctx, 1) // an old version, not the active one
	if err != nil {
		t.Fatalf("ByNumber: %v", err)
	}
	if got.Number() != 1 || !reflect.DeepEqual(got.Content(), v1.Content()) || !got.CreatedAt().Equal(v1.CreatedAt()) {
		t.Errorf("got version %d %+v", got.Number(), got.Content())
	}

	if _, err := repo.ByNumber(ctx, 3); !errors.Is(err, resume.ErrVersionNotFound) {
		t.Errorf("missing version: error = %v, want ErrVersionNotFound", err)
	}
}
