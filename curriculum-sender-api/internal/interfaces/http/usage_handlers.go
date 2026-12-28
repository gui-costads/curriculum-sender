package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// UsageReader gives the LLM spend per month (application.UsageService).
type UsageReader interface {
	MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error)
	CurrentBudget(ctx context.Context) (usage.Budget, error)
}

type usageHandlers struct{ reader UsageReader }

type monthlyUsageResponse struct {
	// Months has the answers that were used, most recent first ([]: none).
	Months []monthResponse `json:"months"`
	// This month against the limit, counting answers that were not used too.
	SpentMicroUSD int64 `json:"spentMicroUsd"`
	LimitMicroUSD int64 `json:"limitMicroUsd"`
}

type monthResponse struct {
	Month          string `json:"month"` // YYYY-MM, UTC
	Generations    int    `json:"generations"`
	Imports        int    `json:"imports"`
	CoverLetters   int    `json:"coverLetters"`
	ChatAnswers    int    `json:"chatAnswers"`
	QuestionRounds int    `json:"questionRounds"`
	InputTokens    int64  `json:"inputTokens"`
	OutputTokens   int64  `json:"outputTokens"`
	CostMicroUSD   int64  `json:"costMicroUsd"` // sum of the known costs
	UnknownCost    int    `json:"unknownCost"`  // entries left out of costMicroUsd
}

func (h usageHandlers) monthly(w http.ResponseWriter, r *http.Request) {
	totals, err := h.reader.MonthlyTotals(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	budget, err := h.reader.CurrentBudget(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	months := make([]monthResponse, 0, len(totals))
	for _, m := range totals {
		months = append(months, monthResponse(m))
	}
	writeJSON(w, http.StatusOK, monthlyUsageResponse{Months: months, SpentMicroUSD: budget.Spent, LimitMicroUSD: budget.Limit})
}
