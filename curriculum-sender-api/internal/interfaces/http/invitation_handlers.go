package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

const (
	invitationPath       = "/api/invitation"
	invitationAcceptPath = invitationPath + "/accept"
)

// InvitationAccepter is what the invitation routes need
// (application.AccountService). Inviting is not here: it is a command run on
// the server, never something the API can do.
type InvitationAccepter interface {
	InvitedEmail(ctx context.Context, token string) (string, error)
	Accept(ctx context.Context, token, password string) (account.Account, error)
}

type invitationHandlers struct {
	invitations InvitationAccepter
}

// post says who is invited. It only reads, but is a POST: the token is a
// secret, and in the address it would end up in logs and in the history.
func (h invitationHandlers) post(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !readSecret(w, r, &req, `{"token": "..."}`) {
		return
	}
	email, err := h.invitations.InvitedEmail(r.Context(), req.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{email})
}

// accept creates the Account and does not sign in: that stays in one route,
// with everything it checks.
func (h invitationHandlers) accept(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readSecret(w, r, &req, `{"token": "...", "password": "..."}`) {
		return
	}
	if _, err := h.invitations.Accept(r.Context(), req.Token, req.Password); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readSecret decodes a body that has a password or a token in it: unlike the
// other routes, a refusal says only the expected shape, without the
// decoder's message, which could repeat part of the body.
func readSecret(w http.ResponseWriter, r *http.Request, req any, shape string) bool {
	body, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := decodeStrict(body, req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be "+shape, nil)
		return false
	}
	return true
}
