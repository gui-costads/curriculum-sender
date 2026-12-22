package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// UsageReader gives the LLM spend per month (application.UsageService).
type UsageReader interface {
	MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error)
}

type usageHandlers struct{ reader UsageReader }

type monthlyUsageResponse struct {
	Months []monthResponse `json:"months"` // most recent first; [] when nothing was spent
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
	months := make([]monthResponse, 0, len(totals))
	for _, m := range totals {
		months = append(months, monthResponse(m))
	}
	writeJSON(w, http.StatusOK, monthlyUsageResponse{Months: months})
}
