package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// ChatAnswerer is what the chat route needs (application.ChatService).
type ChatAnswerer interface {
	Ask(ctx context.Context, postingID, tailoredID string, msgs []tailoring.ChatMessage) (application.ChatReply, error)
}

type chatHandlers struct {
	chat ChatAnswerer
}

// chatRequest is the whole conversation, the last message being the
// question: the API keeps no chat state.
type chatRequest struct {
	Messages []struct {
		Role string `json:"role"`
		Text string `json:"text"`
	} `json:"messages"`
}

// suggestionResponse is a skill, or a highlight when it has an experience.
type suggestionResponse struct {
	Text       string         `json:"text"`
	Experience *experienceRef `json:"experience,omitempty"`
	Unstated   []string       `json:"unstated"` // never null
}

func newSuggestions(list []tailoring.Suggestion) []suggestionResponse {
	out := make([]suggestionResponse, len(list))
	for i, s := range list {
		out[i] = suggestionResponse{Text: s.Text, Unstated: append([]string{}, s.Unstated...)}
		if e := s.Experience; e != nil {
			out[i].Experience = &experienceRef{Company: e.Company, Role: e.Role, StartDate: e.Start.String()}
		}
	}
	return out
}

func (h chatHandlers) post(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req chatRequest
	if err := decodeStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, `request body must be {"messages": [{"role": "user", "text": "..."}]}`, []string{err.Error()})
		return
	}
	msgs := make([]tailoring.ChatMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = tailoring.ChatMessage{Role: tailoring.ChatRole(m.Role), Text: m.Text}
	}
	reply, err := h.chat.Ask(r.Context(), r.PathValue("id"), r.PathValue("tailoredId"), msgs)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Answer      string               `json:"answer"`
		Suggestions []suggestionResponse `json:"suggestions"`
		Usage       *usageResponse       `json:"usage,omitempty"`
	}{reply.Text, newSuggestions(reply.Suggestions), newUsageResponse(reply.Usage)})
}
