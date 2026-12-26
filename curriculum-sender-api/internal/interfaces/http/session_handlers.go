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
	sessionPath = "/api/session"
	// With the __Host- prefix the browser itself demands Secure, Path=/ and no
	// Domain, so a neighbouring subdomain cannot plant this cookie. Browsers
	// treat localhost as secure even without HTTPS.
	sessionCookie = "__Host-session"
)

// SessionManager is what the session routes need (application.SessionService).
type SessionManager interface {
	SignIn(ctx context.Context, in application.SignIn) (application.SignedIn, error)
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

func (h sessionHandlers) post(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req signInRequest
	if err := decodeStrict(body, &req); err != nil {
		// Without the decoder's message: this body has a password in it.
		writeError(w, http.StatusBadRequest, `request body must be {"email": "...", "password": "..."}`, nil)
		return
	}
	in, err := h.sessions.SignIn(r.Context(), application.SignIn{
		Email: req.Email, Password: req.Password, Address: clientAddress(r), PreviousToken: sessionToken(r),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	setSessionCookie(w, in.Token, int(account.SessionLife.Seconds()))
	writeJSON(w, http.StatusOK, sessionResponse{in.Email})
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
	setSessionCookie(w, "", -1) // negative: the browser deletes it now
	w.WriteHeader(http.StatusNoContent)
}

func setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, // no script can read it, not even ours
		Secure:   true,
		SameSite: http.SameSiteStrictMode, // never sent by a request another site starts
	})
}

// sessionToken returns the cookie's token, or "", which no session has.
func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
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
