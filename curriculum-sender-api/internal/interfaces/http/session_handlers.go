package http

import (
	"context"
	"net"
	"net/http"
	"net/netip"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

const (
	sessionPath     = "/api/session"
	sessionCodePath = sessionPath + "/code"
	// With the __Host- prefix the browser itself demands Secure, Path=/ and no
	// Domain, so a neighbouring subdomain cannot plant this cookie. Browsers
	// treat localhost as secure even without HTTPS.
	sessionCookie = "__Host-session"
	// signInCookie holds a right password waiting for the code.
	signInCookie = "__Host-sign-in"
)

// SessionManager is what the session routes need (application.SessionService).
type SessionManager interface {
	SignIn(ctx context.Context, in application.SignIn) (application.PendingSignIn, error)
	EnterCode(ctx context.Context, in application.EnterCode) (application.SignedIn, error)
	Current(ctx context.Context, token string) (application.CurrentSession, error)
	SignOut(ctx context.Context, token, address string) error
}

type sessionHandlers struct {
	sessions SessionManager
}

type signInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type sessionResponse struct {
	Email string `json:"email"`
}

type signInResponse struct {
	Email string         `json:"email"`
	Setup *setupResponse `json:"setup,omitempty"` // only without a second factor yet
}

type setupResponse struct {
	Key string     `json:"key"`
	QR  qrResponse `json:"qr"`
}

type qrResponse struct {
	Size int    `json:"size"`
	Path string `json:"path"`
}

func newSetupResponse(s application.SecondFactorSetup) setupResponse {
	return setupResponse{Key: s.Key, QR: qrResponse{Size: s.QR.Size, Path: s.QR.Path}}
}

type signedInResponse struct {
	Email         string   `json:"email"`
	RecoveryCodes []string `json:"recoveryCodes,omitempty"`
}

// post checks the password, the first of two steps: no session yet.
func (h sessionHandlers) post(w http.ResponseWriter, r *http.Request) {
	var req signInRequest
	if !readSecret(w, r, &req, `{"email": "...", "password": "..."}`) {
		return
	}
	in, err := h.sessions.SignIn(r.Context(), application.SignIn{
		Email: req.Email, Password: req.Password, Address: clientAddress(r),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	setSecretCookie(w, signInCookie, in.Challenge, int(account.ChallengeLife.Seconds()))
	res := signInResponse{Email: in.Email}
	if in.Setup != nil {
		setup := newSetupResponse(*in.Setup)
		res.Setup = &setup
	}
	writeJSON(w, http.StatusOK, res)
}

// postCode checks the second factor and starts the session.
func (h sessionHandlers) postCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !readSecret(w, r, &req, `{"code": "..."}`) {
		return
	}
	in, err := h.sessions.EnterCode(r.Context(), application.EnterCode{
		Challenge: cookieValue(r, signInCookie), Code: req.Code, Address: clientAddress(r), PreviousToken: sessionToken(r),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	setSecretCookie(w, sessionCookie, in.Token, int(account.SessionLife.Seconds()))
	setSecretCookie(w, signInCookie, "", -1)
	writeJSON(w, http.StatusOK, signedInResponse{in.Email, in.RecoveryCodes})
}

func (h sessionHandlers) get(w http.ResponseWriter, r *http.Request) {
	s, err := h.sessions.Current(r.Context(), sessionToken(r))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{s.Email})
}

func (h sessionHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.sessions.SignOut(r.Context(), sessionToken(r), clientAddress(r)); err != nil {
		writeDomainError(w, err)
		return
	}
	setSecretCookie(w, sessionCookie, "", -1) // negative: the browser deletes it now
	w.WriteHeader(http.StatusNoContent)
}

func setSecretCookie(w http.ResponseWriter, name, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, // no script can read it, not even ours
		Secure:   true,
		SameSite: http.SameSiteStrictMode, // never sent by a request another site starts
	})
}

// sessionToken returns the cookie's token, or "", which no session has.
func sessionToken(r *http.Request) string { return cookieValue(r, sessionCookie) }

func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// clientAddress is where the request comes from. It ignores X-Forwarded-For,
// which any client can write. An IPv6 connection usually owns a whole /64,
// so that is what counts as one address.
func clientAddress(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
