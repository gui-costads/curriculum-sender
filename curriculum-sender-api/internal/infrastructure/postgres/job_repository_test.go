//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
)

func samplePosting(t *testing.T, rawURL string) job.Posting {
	t.Helper()
	u, err := job.ParseURL(rawURL)
	if err != nil {
		t.Fatalf("bad test URL: %v", err)
	}
	return job.NewPosting(u, "Desenvolvedor Go", "Acme", savedAt)
}

func TestJobRepository_FindByURLWhenMissing(t *testing.T) {
	repo := NewJobRepository(newTestDB(t))
	u, _ := job.ParseURL("https://jobs.example.com/vaga/1")

	if _, err := repo.FindByURL(context.Background(), u); !errors.Is(err, job.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestJobRepository_SaveAndFindByURL(t *testing.T) {
	repo := NewJobRepository(newTestDB(t))
	ctx := context.Background()
	p := samplePosting(t, "https://jobs.example.com/vaga/1")

	if err := repo.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// A link that normalizes to the same URL finds the same posting.
	again, _ := job.ParseURL("https://JOBS.example.com/vaga/1?utm_source=x#apply")
	got, err := repo.FindByURL(ctx, again)
	if err != nil {
		t.Fatalf("FindByURL: %v", err)
	}

	if got.ID() != p.ID() || got.URL() != p.URL() || got.Title() != p.Title() ||
		got.Company() != p.Company() || !got.CreatedAt().Equal(p.CreatedAt()) {
		t.Errorf("got %+v, want %+v", got, p)
	}
	if got.CreatedAt().Location() != time.UTC {
		t.Errorf("CreatedAt location = %v, want UTC", got.CreatedAt().Location())
	}
}

func TestJobRepository_SameURLTwiceIsConflict(t *testing.T) {
	repo := NewJobRepository(newTestDB(t))
	ctx := context.Background()

	if err := repo.Save(ctx, samplePosting(t, "https://jobs.example.com/vaga/1")); err != nil {
		t.Fatalf("first save: %v", err)
	}
	err := repo.Save(ctx, samplePosting(t, "https://jobs.example.com/vaga/1")) // new ID, same URL
	if !errors.Is(err, job.ErrURLConflict) {
		t.Errorf("error = %v, want ErrURLConflict", err)
	}
}
