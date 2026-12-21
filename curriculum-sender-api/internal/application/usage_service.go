package application

import (
	"context"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// MonthlyUsage adds up the LLM spend per month (generations and imports).
type MonthlyUsage interface {
	MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error)
}

// UsageService answers how much the LLM cost, month by month. Informative
// only: the real bill and the spend limit are in the Anthropic Console.
type UsageService struct {
	totals MonthlyUsage
}

func NewUsageService(totals MonthlyUsage) *UsageService {
	return &UsageService{totals: totals}
}

func (s *UsageService) MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error) {
	return s.totals.MonthlyTotals(ctx)
}
