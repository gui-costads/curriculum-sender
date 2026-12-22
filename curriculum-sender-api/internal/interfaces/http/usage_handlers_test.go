package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeUsageReader struct{ totals []usage.MonthlyTotal }

func (f fakeUsageReader) MonthlyTotals(context.Context) ([]usage.MonthlyTotal, error) {
	return f.totals, nil
}

func newUsageRouter(f fakeUsageReader) http.Handler {
	s := testServices()
	s.Usage = f
	return NewRouter(s, testConfig)
}

func TestMonthlyUsage(t *testing.T) {
	f := fakeUsageReader{totals: []usage.MonthlyTotal{
		{Month: "2026-12", Generations: 2, Imports: 1, InputTokens: 13000, OutputTokens: 4500, CostMicroUSD: 3550, UnknownCost: 1},
	}}
	rec := do(t, newUsageRouter(f), http.MethodGet, "/api/usage/monthly", "")

	want := `{"months":[{"month":"2026-12","generations":2,"imports":1,"coverLetters":0,"chatAnswers":0,"questionRounds":0,"inputTokens":13000,"outputTokens":4500,"costMicroUsd":3550,"unknownCost":1}]}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %d %s\nwant 200 %s", rec.Code, rec.Body, want)
	}
}

func TestMonthlyUsage_NothingSpent(t *testing.T) {
	rec := do(t, newUsageRouter(fakeUsageReader{}), http.MethodGet, "/api/usage/monthly", "")

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"months":[]}` {
		t.Errorf("got %d %s, want 200 with an empty list (not null)", rec.Code, rec.Body)
	}
}
