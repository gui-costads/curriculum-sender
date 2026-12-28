package http

import (
	"context"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

const (
	invitationPath       = "/api/invitation"
	invitationAcceptPath = invitationPath + "/accept"
	recoveryPath         = "/api/recovery"
	recoveryAcceptPath   = recoveryPath + "/accept"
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

// The bodies of both kinds of link.
type linkRequest struct {
	Token string `json:"token"`
}

type newPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

const (
	linkShape        = `{"token": "..."}`
	newPasswordShape = `{"token": "...", "password": "..."}`
)

// post says who is invited. It only reads, but is a POST: the token is a
// secret, and in the address it would end up in logs and in the history.
func (h invitationHandlers) post(w http.ResponseWriter, r *http.Request) {
	var req linkRequest
	if !readSecret(w, r, &req, linkShape) {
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
	var req newPasswordRequest
	if !readSecret(w, r, &req, newPasswordShape) {
		return
	}
	if _, err := h.invitations.Accept(r.Context(), req.Token, req.Password); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Recoverer is what the recovery routes need (application.AccountService).
// Like inviting, making a link is a command on the server.
type Recoverer interface {
	RecoveringEmail(ctx context.Context, token string) (string, error)
	ResetPassword(ctx context.Context, token, password, address string) error
}

type recoveryHandlers struct {
	recoveries Recoverer
}

// post says whose Account the link recovers.
func (h recoveryHandlers) post(w http.ResponseWriter, r *http.Request) {
	var req linkRequest
	if !readSecret(w, r, &req, linkShape) {
		return
	}
	email, err := h.recoveries.RecoveringEmail(r.Context(), req.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{email})
}

// accept changes the password. It does not sign in: the second factor is
// still to be asked for.
func (h recoveryHandlers) accept(w http.ResponseWriter, r *http.Request) {
	var req newPasswordRequest
	if !readSecret(w, r, &req, newPasswordShape) {
		return
	}
	if err := h.recoveries.ResetPassword(r.Context(), req.Token, req.Password, clientAddress(r)); err != nil {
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
