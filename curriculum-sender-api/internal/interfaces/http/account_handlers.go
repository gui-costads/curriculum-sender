package http

import (
	"context"
	"net/http"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

const accountPath = "/api/account"

// ProfileManager is what the account routes need (application.ProfileService).
type ProfileManager interface {
	Get(ctx context.Context, me application.Me) (account.Profile, error)
	ChangePassword(ctx context.Context, me application.Me, password, newPassword string) error
	OfferSecondFactor(ctx context.Context, me application.Me, c application.Confirmation) (application.SecondFactorSetup, error)
	ActivateSecondFactor(ctx context.Context, me application.Me, code string) ([]string, error)
	NewRecoveryCodes(ctx context.Context, me application.Me, c application.Confirmation) ([]string, error)
	EndOtherSessions(ctx context.Context, me application.Me) error
	Delete(ctx context.Context, me application.Me, c application.Confirmation) error
}

type accountHandlers struct {
	profiles ProfileManager
}

type accountResponse struct {
	Email             string          `json:"email"`
	CreatedAt         time.Time       `json:"createdAt"`
	RecoveryCodesLeft int             `json:"recoveryCodesLeft"`
	Sessions          []openSession   `json:"sessions"`
	Events            []securityEvent `json:"events"`
}

type openSession struct {
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
	Address    string    `json:"address,omitempty"`
	Current    bool      `json:"current"`
}

type securityEvent struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Address string    `json:"address"`
}

type confirmationRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

const confirmationShape = `{"password": "...", "code": "..."}`

func me(r *http.Request) application.Me {
	return application.Me{Token: sessionToken(r), Address: clientAddress(r)}
}

func (h accountHandlers) get(w http.ResponseWriter, r *http.Request) {
	p, err := h.profiles.Get(r.Context(), me(r))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	res := accountResponse{Email: p.Email.String(), CreatedAt: p.CreatedAt, RecoveryCodesLeft: p.RecoveryCodes,
		Sessions: []openSession{}, Events: []securityEvent{}}
	for _, s := range p.Sessions {
		res.Sessions = append(res.Sessions, openSession{s.CreatedAt(), s.LastUsedAt(), s.Address, s.Current})
	}
	for _, e := range p.Events {
		res.Events = append(res.Events, securityEvent{e.At, e.Kind, e.Address})
	}
	writeJSON(w, http.StatusOK, res)
}

func (h accountHandlers) postPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password    string `json:"password"`
		NewPassword string `json:"newPassword"`
	}
	if !readSecret(w, r, &req, `{"password": "...", "newPassword": "..."}`) {
		return
	}
	noContent(w, h.profiles.ChangePassword(r.Context(), me(r), req.Password, req.NewPassword))
}

func (h accountHandlers) postSecondFactor(w http.ResponseWriter, r *http.Request) {
	c, ok := readConfirmation(w, r)
	if !ok {
		return
	}
	setup, err := h.profiles.OfferSecondFactor(r.Context(), me(r), c)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSetupResponse(setup))
}

func (h accountHandlers) postActivation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !readSecret(w, r, &req, `{"code": "..."}`) {
		return
	}
	codes, err := h.profiles.ActivateSecondFactor(r.Context(), me(r), req.Code)
	writeRecoveryCodes(w, codes, err)
}

func (h accountHandlers) postRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	c, ok := readConfirmation(w, r)
	if !ok {
		return
	}
	codes, err := h.profiles.NewRecoveryCodes(r.Context(), me(r), c)
	writeRecoveryCodes(w, codes, err)
}

func (h accountHandlers) deleteSessions(w http.ResponseWriter, r *http.Request) {
	noContent(w, h.profiles.EndOtherSessions(r.Context(), me(r)))
}

// postDeletion erases the account. A POST, not a DELETE: it needs a body,
// and some proxies drop the body of a DELETE.
func (h accountHandlers) postDeletion(w http.ResponseWriter, r *http.Request) {
	c, ok := readConfirmation(w, r)
	if !ok {
		return
	}
	if err := h.profiles.Delete(r.Context(), me(r), c); err != nil {
		writeDomainError(w, err)
		return
	}
	setSecretCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func readConfirmation(w http.ResponseWriter, r *http.Request) (application.Confirmation, bool) {
	var req confirmationRequest
	ok := readSecret(w, r, &req, confirmationShape)
	return application.Confirmation{Password: req.Password, Code: req.Code}, ok
}

func writeRecoveryCodes(w http.ResponseWriter, codes []string, err error) {
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"recoveryCodes": codes})
}

func noContent(w http.ResponseWriter, err error) {
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
