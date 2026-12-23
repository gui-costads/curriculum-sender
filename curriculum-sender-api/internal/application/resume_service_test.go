package application

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
)

var fixedNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func newService() (*ResumeService, *memory.ResumeRepository) {
	repo := memory.NewResumeRepository()
	// The clock is injected so tests are deterministic.
	return NewResumeService(repo, func() time.Time { return fixedNow }), repo
}

func sampleResume(name string) resume.Resume {
	return resume.Resume{
		Name:      name,
		Education: []resume.Education{{Institution: "University of London", Degree: "BSc"}},
	}
}

func TestSaveResume_FirstSaveCreatesVersionOne(t *testing.T) {
	svc, _ := newService()

	v, err := svc.SaveResume(context.Background(), sampleResume("Ada"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.Number() != 1 {
		t.Errorf("Number() = %d, want 1", v.Number())
	}
	if !v.CreatedAt().Equal(fixedNow) {
		t.Errorf("CreatedAt() = %v, want %v", v.CreatedAt(), fixedNow)
	}
}

// Postgres keeps microseconds; Go's clock has nanoseconds. Truncating at
// creation makes the PUT response match what a later GET reads back.
func TestSaveResume_CreatedAtHasMicrosecondPrecision(t *testing.T) {
	withNanos := time.Date(2026, 12, 5, 10, 0, 0, 123456789, time.UTC)
	svc := NewResumeService(memory.NewResumeRepository(), func() time.Time { return withNanos })

	v, err := svc.SaveResume(context.Background(), sampleResume("Ada"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := withNanos.Truncate(time.Microsecond); !v.CreatedAt().Equal(want) {
		t.Errorf("CreatedAt() = %v, want %v", v.CreatedAt(), want)
	}
}

func TestSaveResume_NextSaveCreatesNextVersion(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	_, _ = svc.SaveResume(ctx, sampleResume("Ada"))

	v, err := svc.SaveResume(ctx, sampleResume("Ada King"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.Number() != 2 {
		t.Errorf("Number() = %d, want 2", v.Number())
	}
}

func TestSaveResume_InvalidResumeIsNotSaved(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()

	_, err := svc.SaveResume(ctx, resume.Resume{}) // no name, no experience/education
	if !errors.Is(err, resume.ErrNameRequired) {
		t.Fatalf("error = %v, want ErrNameRequired", err)
	}
	if _, err := svc.GetResume(ctx); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("GetResume after invalid save: error = %v, want ErrNotFound", err)
	}
}

func TestGetResume_ReturnsLatestVersion(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	_, _ = svc.SaveResume(ctx, sampleResume("Ada"))
	_, _ = svc.SaveResume(ctx, sampleResume("Ada King"))

	v, err := svc.GetResume(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.Number() != 2 || v.Content().Name != "Ada King" {
		t.Errorf("got version %d %q, want 2 \"Ada King\"", v.Number(), v.Content().Name)
	}
}

func TestGetResume_NothingSavedYet(t *testing.T) {
	svc, _ := newService()

	if _, err := svc.GetResume(context.Background()); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestMemoryRepository_RejectsDuplicateVersionNumber(t *testing.T) {
	_, repo := newService()
	ctx := context.Background()
	v1, _ := resume.FirstVersion(sampleResume("Ada"), fixedNow)

	if err := repo.Save(ctx, v1); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := repo.Save(ctx, v1); !errors.Is(err, resume.ErrVersionConflict) {
		t.Errorf("second save of version 1: error = %v, want ErrVersionConflict", err)
	}
}

// A TailoredResume points to the version it was made from, which may no
// longer be the active one: old versions stay readable.
func TestGetResumeVersion(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	_, _ = svc.SaveResume(ctx, sampleResume("Ada"))
	_, _ = svc.SaveResume(ctx, sampleResume("Ada King"))

	v, err := svc.GetResumeVersion(ctx, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.Number() != 1 || v.Content().Name != "Ada" {
		t.Errorf("got version %d %q, want 1 \"Ada\"", v.Number(), v.Content().Name)
	}

	for _, n := range []int{3, 0, -1, math.MaxInt32 + 1} { // the column is a Postgres integer (32 bits)
		if _, err := svc.GetResumeVersion(ctx, n); !errors.Is(err, resume.ErrVersionNotFound) {
			t.Errorf("version %d: error = %v, want ErrVersionNotFound", n, err)
		}
	}
}

// The new version starts from the active one, so an edit made after the
// chat started is kept.
func TestAddToResume_CreatesAVersionFromTheActiveOne(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	_, _ = svc.SaveResume(ctx, sampleResume("Ada"))
	_, _ = svc.SaveResume(ctx, sampleResume("Ada King"))

	v, err := svc.AddToResume(ctx, resume.Additions{Skills: []string{"Claude Code"}})
	if err != nil {
		t.Fatal(err)
	}
	if c := v.Content(); v.Number() != 3 || c.Name != "Ada King" || len(c.Skills) != 1 {
		t.Errorf("got version %d %+v", v.Number(), c)
	}
}

func TestAddToResume_NothingNewSavesNothing(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	if _, err := svc.AddToResume(ctx, resume.Additions{Skills: []string{"Go"}}); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("without a resume: err = %v, want ErrNotFound", err)
	}
	_, _ = svc.SaveResume(ctx, sampleResume("Ada"))
	if _, err := svc.AddToResume(ctx, resume.Additions{}); !errors.Is(err, resume.ErrNothingToAdd) {
		t.Errorf("err = %v, want ErrNothingToAdd", err)
	}
	if v, _ := svc.GetResume(ctx); v.Number() != 1 {
		t.Errorf("active version = %d, want 1", v.Number())
	}
}
