package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
)

// errorResponse is the body of every error: a summary plus, when there are
// several problems, one detail per problem.
type errorResponse struct {
	Error   string   `json:"error"`
	Details []string `json:"details,omitempty"`
}

// writeDomainError is the only place where domain errors become HTTP status
// codes, so the domain never needs to know about HTTP.
func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, resumejson.ErrInvalidJSON):
		writeError(w, http.StatusBadRequest, "request body is not a valid resume document", details(err))
	case errors.Is(err, resume.ErrInvalid): // well-formed request, broken business rule
		writeError(w, http.StatusUnprocessableEntity, "resume is invalid", details(err))
	case errors.Is(err, resume.ErrNotFound):
		writeError(w, http.StatusNotFound, "no resume saved yet", nil)
	case errors.Is(err, resume.ErrVersionConflict):
		writeError(w, http.StatusConflict, "resume was changed at the same time, try again", nil)
	default:
		// Unknown errors may contain internals (SQL, hosts...): log them, but
		// send the client only a generic message.
		slog.Error("unexpected error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error", nil)
	}
}

func writeError(w http.ResponseWriter, status int, msg string, details []string) {
	writeJSON(w, status, errorResponse{Error: msg, Details: details})
}

// details splits an error built with errors.Join into one message per error.
func details(err error) []string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var out []string
		for _, e := range joined.Unwrap() {
			out = append(out, e.Error())
		}
		return out
	}
	return []string{err.Error()}
}
