package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// QuestionAsker is what the questions route needs (application.QuestionService).
type QuestionAsker interface {
	AskBeforeTailoring(ctx context.Context, in application.QuestionInput) (tailoring.Questions, error)
}

type questionHandlers struct {
	asker QuestionAsker
}

type questionsRequest struct {
	URL         string `json:"url"`
	Description string `json:"description"`
}

type questionResponse struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

// post returns what Claude wants to ask before tailoring. POST, although
// nothing is created: each call costs money, so it must not be cached,
// prefetched or triggered by a link.
func (h questionHandlers) post(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req questionsRequest
	if err := decodeStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, `request body must be {"url": "...", "description": "optional pasted job text"}`, []string{err.Error()})
		return
	}
	qs, err := h.asker.AskBeforeTailoring(r.Context(), application.QuestionInput(req))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	list := make([]questionResponse, len(qs.List)) // [] and never null in JSON
	for i, q := range qs.List {
		list[i] = questionResponse{Question: q.Text, Reason: q.Reason}
	}
	writeJSON(w, http.StatusOK, struct {
		Questions []questionResponse `json:"questions"`
		Usage     *usageResponse     `json:"usage,omitempty"`
	}{list, newUsageResponse(qs.Usage)})
}
