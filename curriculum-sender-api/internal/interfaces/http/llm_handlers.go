package http

import (
	"context"
	"net/http"
)

// LLMChecker confirms that Claude can be called (key accepted, model
// known) without spending anything. llm.Claude satisfies it.
type LLMChecker interface {
	Check(ctx context.Context) error
}

type llmHandlers struct {
	checker LLMChecker
}

// status answers GET /api/llm/status: 200 {"status": "ok"}, or the same
// 503 + code the routes that call Claude give, so the front can warn the
// Owner before a job is sent.
func (h llmHandlers) status(w http.ResponseWriter, r *http.Request) {
	if err := h.checker.Check(r.Context()); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
