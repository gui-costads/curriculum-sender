package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// IgnoredTermsStore reads and replaces the job terms the coverage leaves
// out. application.JobService satisfies it.
type IgnoredTermsStore interface {
	IgnoredTerms(ctx context.Context) (tailoring.IgnoredTerms, error)
	SaveIgnoredTerms(ctx context.Context, raw []string) (tailoring.IgnoredTerms, error)
}

type ignoredTermsHandlers struct {
	store IgnoredTermsStore
}

type ignoredTermsBody struct {
	Terms []string `json:"terms"`
}

func (h ignoredTermsHandlers) get(w http.ResponseWriter, r *http.Request) {
	terms, err := h.store.IgnoredTerms(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeIgnoredTerms(w, terms)
}

// put replaces the whole list (PUT: the body is the new state, so sending
// it twice gives the same result) and answers with the list as stored.
func (h ignoredTermsHandlers) put(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req ignoredTermsBody
	if err := decodeStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, `request body must be {"terms": ["..."]}`, []string{err.Error()})
		return
	}
	terms, err := h.store.SaveIgnoredTerms(r.Context(), req.Terms)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeIgnoredTerms(w, terms)
}

func writeIgnoredTerms(w http.ResponseWriter, t tailoring.IgnoredTerms) {
	terms := t.Terms()
	if terms == nil {
		terms = []string{} // [] and never null in JSON
	}
	writeJSON(w, http.StatusOK, ignoredTermsBody{Terms: terms})
}
