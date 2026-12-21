package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth_ReturnsOK(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	newTestRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if body := rec.Body.String(); body != `{"status":"ok"}`+"\n" {
		t.Errorf("body = %q, want {\"status\":\"ok\"}", body)
	}
}

func TestHealth_OnlyAcceptsGET(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/health", nil)
	rec := httptest.NewRecorder()

	newTestRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// The front (when built in) answers every path the API does not own, behind
// the same Host check and headers; the API's responses keep their own CSP.
func TestRouter_ServesTheFront(t *testing.T) {
	front := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Write([]byte("<app-root></app-root>"))
	})
	cfg := testConfig
	cfg.Front = front
	router := NewRouter(testServices(), cfg)

	rec := do(t, router, http.MethodGet, "/vagas/123", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<app-root>") {
		t.Errorf("GET /vagas/123 = %d %s, want the app", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'self'" {
		t.Errorf("front CSP = %q, want the front's own", got)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("front lost the shared headers: %v", rec.Header())
	}

	rec = do(t, router, http.MethodGet, "/health", "")
	if got := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(got, "default-src 'none'") {
		t.Errorf("API CSP = %q, want default-src 'none'", got)
	}

	// The Host check covers the front too (DNS rebinding).
	req := httptest.NewRequest(http.MethodGet, "/vagas", nil)
	req.Host = "evil.example"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign Host = %d, want 403", rec.Code)
	}
}

// Without the front, unknown paths stay a plain 404.
func TestRouter_NoFront(t *testing.T) {
	if rec := do(t, newTestRouter(), http.MethodGet, "/vagas", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /vagas without a front = %d, want 404", rec.Code)
	}
}
