package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// What ng build writes (autoCsp puts the CSP in a <meta>), trimmed.
const builtIndex = `<!doctype html>
<html lang="pt-BR">
  <head><meta http-equiv="Content-Security-Policy" content="script-src 'strict-dynamic' 'sha256-AAA=' https: 'unsafe-inline';object-src 'none';base-uri 'self';">
  <title>Curriculum Sender</title></head>
  <body><app-root></app-root></body>
</html>`

func built() fstest.MapFS {
	return fstest.MapFS{
		"index.html":     {Data: []byte(builtIndex)},
		"main-ABC123.js": {Data: []byte("console.log('app')")},
		"styles-XYZ.css": {Data: []byte("body{}")},
		"favicon.ico":    {Data: []byte{0, 0, 1, 0}},
		".gitkeep":       {Data: nil},
	}
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestFront_ServesFilesAndTheAppForItsRoutes(t *testing.T) {
	h := New(built())
	tests := []struct {
		path, wantType, wantBody string
	}{
		{"/", "text/html", "<app-root>"},
		{"/vagas", "text/html", "<app-root>"}, // an Angular route, not a file
		{"/vagas/6f1c3e1a-0000-4000-8000-000000000001", "text/html", "<app-root>"},
		{"/main-ABC123.js", "text/javascript", "console.log"},
		{"/styles-XYZ.css", "text/css", "body{}"},
	}
	for _, tt := range tests {
		rec := get(t, h, tt.path)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), tt.wantType) || !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("GET %s = %d %q %.40q; want 200 %s with %q", tt.path, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), tt.wantType, tt.wantBody)
		}
	}
}

func TestFront_NotFound(t *testing.T) {
	h := New(built())
	for _, path := range []string{
		"/api/nothing-here", // the API's own 404, never the app
		"/api",
		"/main-OLD.js", // a missing asset must not come back as HTML
		"/.gitkeep",    // the placeholder is not part of the site
	} {
		if rec := get(t, h, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

// The browser enforces the header and the <meta> together, so the header
// must let the app's own scripts run (the same hashes as the build) and
// keep everything else to this origin.
func TestFront_ContentSecurityPolicy(t *testing.T) {
	rec := get(t, New(built()), "/vagas")
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'strict-dynamic' 'sha256-AAA=' https: 'unsafe-inline'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
}

// Without a script-src in the build, the header falls back to scripts from
// this origin only: the app may break, but nothing inline runs.
func TestFront_CSPWithoutMeta(t *testing.T) {
	fsys := built()
	fsys["index.html"] = &fstest.MapFile{Data: []byte("<html><body><app-root></app-root></body></html>")}
	csp := get(t, New(fsys), "/").Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "; script-src 'self'; ") {
		t.Errorf("CSP = %q, want script-src 'self' only", csp)
	}
}

// A clone that never built the front still compiles and runs: the API
// works, and the browser is told how to build the front.
func TestFront_NotBuilt(t *testing.T) {
	h := New(fstest.MapFS{".gitkeep": {Data: nil}})
	rec := get(t, h, "/vagas")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "npm run build:api") {
		t.Errorf("got %d %q, want 404 explaining how to build the front", rec.Code, rec.Body)
	}
}
