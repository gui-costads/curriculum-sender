//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// savedParents stores what a TailoredResume references (foreign keys): a
// ResumeVersion and a JobPosting.
func savedParents(t *testing.T, db *pgxpool.Pool) (job.Posting, resume.Version) {
	t.Helper()
	ctx := context.Background()
	v, err := resume.FirstVersion(sample(t, "Ada"), savedAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewResumeRepository(db).Save(ctx, v); err != nil {
		t.Fatalf("saving resume version: %v", err)
	}
	p := samplePosting(t, "https://jobs.example.com/vaga/1")
	if err := NewJobRepository(db).Save(ctx, p); err != nil {
		t.Fatalf("saving posting: %v", err)
	}
	return p, v
}

func sampleTailored(t *testing.T, id string, p job.Posting, v resume.Version, at time.Time) tailoring.TailoredResume {
	t.Helper()
	start, _ := resume.ParseYearMonth("2022-01")
	content := tailoring.Content{
		Name:     "Ada",
		Headline: "Go Developer",
		Skills:   []string{"Go"},
		Experiences: []tailoring.Experience{{
			Company: "Acme", Role: "Developer", Period: resume.Period{Start: start},
			Highlights: []tailoring.Highlight{{Text: "Built a billing API in Go", Source: 0}},
		}},
	}
	// Restore builds a value directly: these tests are about storage, not
	// about the fabrication check.
	tr, err := tailoring.RestoreTailoredResume(id, string(p.ID()), v.Number(), "Hiring a Go developer.", content, at)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestTailoredResumeRepository_SaveAndListByPosting(t *testing.T) {
	db := newTestDB(t)
	repo := NewTailoredResumeRepository(db)
	ctx := context.Background()
	p, v := savedParents(t, db)

	older := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000001", p, v, savedAt)
	newer := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000002", p, v, savedAt.Add(time.Hour))
	for _, tr := range []tailoring.TailoredResume{older, newer} {
		if err := repo.Save(ctx, tr); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	got, err := repo.ListByPosting(ctx, p.ID())
	if err != nil {
		t.Fatalf("ListByPosting: %v", err)
	}
	if len(got) != 2 || got[0].ID() != newer.ID() || got[1].ID() != older.ID() {
		t.Fatalf("got %v, want [newer, older]", got)
	}
	g := got[0]
	if g.PostingID() != p.ID() || g.ResumeVersion() != v.Number() || g.JobDescription() != newer.JobDescription() ||
		!g.CreatedAt().Equal(newer.CreatedAt()) || g.CreatedAt().Location() != time.UTC {
		t.Errorf("got %+v, want %+v", g, newer)
	}
	if !reflect.DeepEqual(g.Content(), newer.Content()) {
		t.Errorf("content changed in storage:\n got  %+v\n want %+v", g.Content(), newer.Content())
	}
}

// Usage is stored as it was; a record without it (saved before it was
// recorded) comes back without it, and an unknown cost stays unknown.
func TestTailoredResumeRepository_Usage(t *testing.T) {
	db := newTestDB(t)
	repo := NewTailoredResumeRepository(db)
	ctx := context.Background()
	p, v := savedParents(t, db)

	known := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 9000, OutputTokens: 3000, CostMicroUSD: 2400, CostKnown: true}
	unknown := usage.Usage{Model: "claude-future-9", InputTokens: 100, OutputTokens: 10}
	none := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000011", p, v, savedAt)
	withKnown := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000012", p, v, savedAt.Add(time.Hour)).WithUsage(known)
	withUnknown := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000013", p, v, savedAt.Add(2*time.Hour)).WithUsage(unknown)
	for _, tr := range []tailoring.TailoredResume{none, withKnown, withUnknown} {
		if err := repo.Save(ctx, tr); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	got, err := repo.ListByPosting(ctx, p.ID())
	if err != nil || len(got) != 3 {
		t.Fatalf("ListByPosting = %v, %v", got, err)
	}
	if u, ok := got[0].Usage(); !ok || u != unknown {
		t.Errorf("unknown cost: %+v, %v; want %+v", u, ok, unknown)
	}
	if u, ok := got[1].Usage(); !ok || u != known {
		t.Errorf("known cost: %+v, %v; want %+v", u, ok, known)
	}
	if u, ok := got[2].Usage(); ok {
		t.Errorf("no usage: got %+v", u)
	}
}

func TestTailoredResumeRepository_ListByPostingWhenNone(t *testing.T) {
	db := newTestDB(t)
	p, _ := savedParents(t, db)

	got, err := NewTailoredResumeRepository(db).ListByPosting(context.Background(), p.ID())
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want empty, nil", got, err)
	}
}

func TestTailoredResumeRepository_RejectsUnknownPosting(t *testing.T) {
	db := newTestDB(t)
	_, v := savedParents(t, db)
	u, _ := job.ParseURL("https://jobs.example.com/never-saved")
	ghost := job.NewPosting(u, "", "", savedAt)

	err := NewTailoredResumeRepository(db).Save(context.Background(), sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000003", ghost, v, savedAt))
	if err == nil {
		t.Error("saving a TailoredResume for a posting that does not exist must fail (foreign key)")
	}
}

func TestJobRepository_FindByIDAndList(t *testing.T) {
	repo := NewJobRepository(newTestDB(t))
	ctx := context.Background()

	if _, err := repo.FindByID(ctx, job.NewID()); err != job.ErrNotFound {
		t.Errorf("FindByID missing: err = %v, want ErrNotFound", err)
	}

	first := samplePosting(t, "https://jobs.example.com/vaga/1")
	u, _ := job.ParseURL("https://jobs.example.com/vaga/2")
	second := job.NewPosting(u, "Outra", "Beta", savedAt.Add(time.Hour))
	for _, p := range []job.Posting{first, second} {
		if err := repo.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.FindByID(ctx, second.ID())
	if err != nil || got.URL() != second.URL() || got.Title() != "Outra" {
		t.Errorf("FindByID = %+v, %v", got, err)
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 || list[0].ID() != second.ID() || list[1].ID() != first.ID() {
		t.Errorf("List = %v, want [second, first] (most recent first)", list)
	}
}

// The Owner's answers are part of what generated it; without any, none.
func TestTailoredResumeRepository_Guidance(t *testing.T) {
	db := newTestDB(t)
	repo := NewTailoredResumeRepository(db)
	ctx := context.Background()
	p, v := savedParents(t, db)
	g := []tailoring.Guidance{{Question: "O que destacar?", Answer: "A API de \"cobrança\"."}}
	without := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000021", p, v, savedAt)
	with := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000022", p, v, savedAt.Add(time.Hour)).WithGuidance(g)
	for _, tr := range []tailoring.TailoredResume{without, with} {
		if err := repo.Save(ctx, tr); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	got, err := repo.ListByPosting(ctx, p.ID())
	if err != nil || len(got) != 2 {
		t.Fatalf("ListByPosting = %v, %v", got, err)
	}
	if !reflect.DeepEqual(got[0].Guidance(), g) || len(got[1].Guidance()) != 0 {
		t.Errorf("guidance = %+v and %+v", got[0].Guidance(), got[1].Guidance())
	}
}
