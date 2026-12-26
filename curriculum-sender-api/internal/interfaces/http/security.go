package http

import (
	"log/slog"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// There is no login (ADR 0001): whoever reaches the API is the Owner. So the
// API must only be reachable by the Owner's own browser and tools. These
// layers enforce that; each one is a middleware — a function that wraps a
// handler and runs before (or around) it.

// DefaultAllowedHosts are the names an installation answers to when it only
// listens on the local machine.
var DefaultAllowedHosts = []string{"localhost", "127.0.0.1", "::1"}

// Config holds the HTTP layer's security settings.
type Config struct {
	// AllowedHosts are the host names (without port) accepted in the Host
	// header; anything else is refused (DNS rebinding protection).
	AllowedHosts []string
	// Front, if set, serves the built Angular app on every path the API
	// does not own (web.New). It sets its own Content-Security-Policy.
	Front http.Handler
	// Owner says whose data a request reads and writes. Without it every
	// use case that needs an Owner fails (owner.ErrMissing).
	Owner func(*http.Request) (owner.ID, error)
}

// identify makes the API routes act as the request's Owner; the health check,
// the front's files and signing in belong to nobody. Identification that fails stops
// the request here.
func identify(next http.Handler, find func(*http.Request) (owner.ID, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if find == nil || !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == sessionPath {
			next.ServeHTTP(w, r)
			return
		}
		id, err := find(r)
		if err != nil {
			slog.Error("identifying the owner", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(owner.NewContext(r.Context(), id)))
	})
}

// secure wraps the routes, outermost first: headers on every response, then
// the Host check, then CSRF protection.
func secure(h http.Handler, cfg Config) http.Handler {
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross-origin request refused", nil)
	}))
	return securityHeaders(checkHost(csrf.Handler(h), cfg.AllowedHosts))
}

// securityHeaders sets headers that tell the browser to be strict with our
// responses. The API only returns JSON, so the CSP forbids everything.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")                                     // never guess a type other than Content-Type
		h.Set("X-Frame-Options", "DENY")                                               // no embedding in frames (clickjacking)
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'") // a response loads nothing and runs nothing
		h.Set("Referrer-Policy", "no-referrer")                                        // links never leak our URLs
		h.Set("Cache-Control", "no-store")                                             // the resume is personal data: no caches
		next.ServeHTTP(w, r)
	})
}

// checkHost refuses requests whose Host header is not an allowed name.
// Without it, DNS rebinding lets a malicious site read the API: the site's
// domain starts resolving to 127.0.0.1, and the browser treats the API as
// that site's own origin. The Host header still carries the site's name.
func checkHost(next http.Handler, allowed []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(allowed, hostname(r.Host)) {
			writeError(w, http.StatusForbidden, "unknown host", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostname drops the port and IPv6 brackets: "[::1]:8080" → "::1".
func hostname(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

// isJSON reports whether the request declares a JSON body.
func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}
