package application

import (
	"context"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// MonthlyUsage adds up the LLM spend per month (generations and imports).
type MonthlyUsage interface {
	MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error)
}

// UsageService answers how much the LLM cost, month by month, and how
// much of the monthly limit is left. Estimates: the real bill is in the
// Anthropic Console.
type UsageService struct {
	totals MonthlyUsage
	ledger Ledger
	now    func() time.Time
}

func NewUsageService(totals MonthlyUsage, ledger Ledger, now func() time.Time) *UsageService {
	return &UsageService{totals: totals, ledger: ledger, now: now}
}

func (s *UsageService) MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error) {
	return s.totals.MonthlyTotals(ctx)
}

// CurrentBudget is this month's spending and limit, as the Meter sees them.
func (s *UsageService) CurrentBudget(ctx context.Context) (usage.Budget, error) {
	return s.ledger.Budget(ctx, usage.MonthStart(s.now()))
}
