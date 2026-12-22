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

func TestUsageRepository_MonthlyTotals(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewUsageRepository(db)

	if got, err := repo.MonthlyTotals(ctx); err != nil || len(got) != 0 {
		t.Fatalf("nothing spent: MonthlyTotals = %v, %v; want none", got, err)
	}

	// December 2026: two generations (one saved before usage existed) and
	// one import. November: one import whose price was unknown.
	dec := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	p, v := savedParents(t, db)
	tailored := NewTailoredResumeRepository(db)
	withUsage := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000021", p, v, dec).
		WithUsage(usage.Usage{Model: "claude-haiku-5-5", InputTokens: 9000, OutputTokens: 3000, CostMicroUSD: 2400, CostKnown: true})
	old := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000022", p, v, dec.Add(time.Hour))
	for _, tr := range []tailoring.TailoredResume{withUsage, old} {
		if err := tailored.Save(ctx, tr); err != nil {
			t.Fatalf("saving tailored resume: %v", err)
		}
	}
	imports := []struct {
		u  usage.Usage
		at time.Time
	}{
		{usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 1500, CostMicroUSD: 1150, CostKnown: true}, dec.Add(2 * time.Hour)},
		{usage.Usage{Model: "claude-future-9", InputTokens: 100, OutputTokens: 10}, time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)},
	}
	for _, i := range imports {
		if err := repo.SaveImport(ctx, i.u, i.at); err != nil {
			t.Fatalf("SaveImport: %v", err)
		}
	}

	got, err := repo.MonthlyTotals(ctx)
	if err != nil {
		t.Fatalf("MonthlyTotals: %v", err)
	}
	want := []usage.MonthlyTotal{
		{Month: "2026-12", Generations: 2, Imports: 1, InputTokens: 13000, OutputTokens: 4500, CostMicroUSD: 3550, UnknownCost: 1},
		{Month: "2026-11", Imports: 1, InputTokens: 100, OutputTokens: 10, UnknownCost: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MonthlyTotals =\n %+v\nwant\n %+v", got, want)
	}
}

// The month is the UTC one, like the Console's monthly spend: 22:00 on the
// last day in São Paulo (UTC-3) is already the next month.
func TestUsageRepository_MonthIsUTC(t *testing.T) {
	repo := NewUsageRepository(newTestDB(t))
	ctx := context.Background()
	sp := time.FixedZone("UTC-3", -3*60*60)
	u := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 1, OutputTokens: 1, CostMicroUSD: 1, CostKnown: true}
	if err := repo.SaveImport(ctx, u, time.Date(2026, 11, 30, 22, 0, 0, 0, sp)); err != nil {
		t.Fatal(err)
	}
	got, err := repo.MonthlyTotals(ctx)
	if err != nil || len(got) != 1 || got[0].Month != "2026-12" {
		t.Errorf("MonthlyTotals = %+v, %v; want one total for 2026-12", got, err)
	}
}

// Chat answers are not saved, but they were paid for: they count too.
func TestUsageRepository_CountsChatAnswers(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewUsageRepository(db)
	at := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	known := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 200, CostMicroUSD: 500, CostKnown: true}
	unknown := usage.Usage{Model: "claude-new-model", InputTokens: 100, OutputTokens: 10}
	for _, u := range []usage.Usage{known, unknown} {
		if err := repo.SaveChat(ctx, u, at); err != nil {
			t.Fatalf("SaveChat: %v", err)
		}
	}

	got, err := repo.MonthlyTotals(ctx)
	if err != nil || len(got) != 1 {
		t.Fatalf("MonthlyTotals = %+v, %v", got, err)
	}
	want := usage.MonthlyTotal{Month: "2026-12", ChatAnswers: 2, InputTokens: 4100, OutputTokens: 210, CostMicroUSD: 500, UnknownCost: 1}
	if got[0] != want {
		t.Errorf("total = %+v, want %+v", got[0], want)
	}
}

// The questions asked before generating are not saved, but they cost money.
func TestUsageRepository_CountsQuestionRounds(t *testing.T) {
	repo := NewUsageRepository(newTestDB(t))
	ctx := context.Background()
	u := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 2000, OutputTokens: 300, CostMicroUSD: 350, CostKnown: true}
	if err := repo.SaveQuestions(ctx, u, time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SaveQuestions: %v", err)
	}

	got, err := repo.MonthlyTotals(ctx)
	want := usage.MonthlyTotal{Month: "2026-12", QuestionRounds: 1, InputTokens: 2000, OutputTokens: 300, CostMicroUSD: 350}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("MonthlyTotals = %+v, %v; want %+v", got, err, want)
	}
}
