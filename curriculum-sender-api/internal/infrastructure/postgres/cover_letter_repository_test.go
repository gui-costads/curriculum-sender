//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

func TestCoverLetterRepository_SaveAndLatest(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	p, v := savedParents(t, db)
	tailored := NewTailoredResumeRepository(db)
	first := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000031", p, v, savedAt)
	second := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000032", p, v, savedAt.Add(time.Hour))
	for _, tr := range []tailoring.TailoredResume{first, second} {
		if err := tailored.Save(ctx, tr); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewCoverLetterRepository(db)
	paragraphs := []tailoring.Paragraph{
		{Text: "I am applying.", Sources: []tailoring.HighlightRef{}},
		{Text: "I built a billing API in Go.", Sources: []tailoring.HighlightRef{{Entry: 0, Highlight: 0}, {Section: tailoring.InProjects, Entry: 1, Highlight: 0}}},
	}
	used := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 3000, OutputTokens: 600, CostMicroUSD: 600, CostKnown: true}
	older := mustLetter(t, "6f1c3e1a-0000-4000-8000-000000000041", first.ID(), paragraphs[:1], savedAt, usage.Usage{})
	latest := mustLetter(t, "6f1c3e1a-0000-4000-8000-000000000042", first.ID(), paragraphs, savedAt.Add(time.Minute), used)
	for _, c := range []tailoring.CoverLetter{older, latest} {
		if err := repo.Save(ctx, c); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	got, err := repo.LatestByTailoredResumes(ctx, []tailoring.ID{first.ID(), second.ID()})
	if err != nil {
		t.Fatalf("LatestByTailoredResumes: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got letters for %d tailored resumes, want only the first's", len(got))
	}
	c := got[first.ID()]
	if c.ID() != latest.ID() || !reflect.DeepEqual(c.Paragraphs(), paragraphs) || !c.CreatedAt().Equal(latest.CreatedAt()) {
		t.Errorf("latest = %+v, want %+v", c, latest)
	}
	if u, ok := c.Usage(); !ok || u != used {
		t.Errorf("usage = %+v, %v; want %+v", u, ok, used)
	}

	if none, err := repo.LatestByTailoredResumes(ctx, nil); err != nil || len(none) != 0 {
		t.Errorf("no ids: %v, %v", none, err)
	}
}

// Letters cost money too: they count in the month's total.
func TestUsageRepository_CountsCoverLetters(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	p, v := savedParents(t, db)
	tr := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000051", p, v, savedAt)
	if err := NewTailoredResumeRepository(db).Save(ctx, tr); err != nil {
		t.Fatal(err)
	}
	used := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 3000, OutputTokens: 600, CostMicroUSD: 600, CostKnown: true}
	letter := mustLetter(t, "6f1c3e1a-0000-4000-8000-000000000052", tr.ID(), []tailoring.Paragraph{{Text: "Hello."}}, savedAt, used)
	if err := NewCoverLetterRepository(db).Save(ctx, letter); err != nil {
		t.Fatal(err)
	}

	got, err := NewUsageRepository(db).MonthlyTotals(ctx)
	if err != nil || len(got) != 1 {
		t.Fatalf("MonthlyTotals = %+v, %v", got, err)
	}
	want := usage.MonthlyTotal{Month: "2026-12", Generations: 1, CoverLetters: 1, InputTokens: 3000, OutputTokens: 600, CostMicroUSD: 600, UnknownCost: 1}
	if got[0] != want {
		t.Errorf("total = %+v, want %+v", got[0], want)
	}
}

func mustLetter(t *testing.T, id string, tailoredID tailoring.ID, ps []tailoring.Paragraph, at time.Time, u usage.Usage) tailoring.CoverLetter {
	t.Helper()
	c, err := tailoring.RestoreCoverLetter(id, string(tailoredID), ps, at, u)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
