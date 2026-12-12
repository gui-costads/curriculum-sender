package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// testConfig accepts "example.com", the Host that httptest.NewRequest uses,
// besides the loopback names a real installation accepts.
var testConfig = Config{AllowedHosts: append([]string{"example.com"}, DefaultAllowedHosts...)}

func send(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		if k == "Host" {
			req.Host = v // net/http keeps Host in its own field, not in Header
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Every response carries the headers, errors included: they cost nothing
// and close whole classes of browser attacks.
func TestSecurityHeaders(t *testing.T) {
	h := newTestRouter()
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"ok":           send(h, http.MethodGet, "/health", "", nil),
		"unknown host": send(h, http.MethodGet, "/health", "", map[string]string{"Host": "evil.example"}),
		"not found":    send(h, http.MethodGet, "/nope", "", nil),
	} {
		want := map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
			"Referrer-Policy":         "no-referrer",
			"Cache-Control":           "no-store",
			"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		}
		for k, v := range want {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", name, k, got, v)
			}
		}
	}
}

// DNS rebinding: a malicious site makes its own domain resolve to 127.0.0.1,
// so the browser sees the API as "same origin". The Host header still says
// the attacker's domain — that is what gives it away.
func TestHostCheck(t *testing.T) {
	h := NewRouter(testServices(), Config{AllowedHosts: DefaultAllowedHosts})
	tests := []struct {
		host string
		want int
	}{
		{"localhost:8080", http.StatusOK},
		{"LOCALHOST:8080", http.StatusOK},
		{"127.0.0.1:8080", http.StatusOK},
		{"[::1]:8080", http.StatusOK},
		{"localhost", http.StatusOK},
		{"evil.example:8080", http.StatusForbidden},
		{"localhost.evil.example", http.StatusForbidden},
		{"", http.StatusForbidden},
	}
	for _, tt := range tests {
		rec := send(h, http.MethodGet, "/health", "", map[string]string{"Host": tt.host})
		if rec.Code != tt.want {
			t.Errorf("Host %q: status = %d, want %d", tt.host, rec.Code, tt.want)
		}
	}
}

// CSRF: any page the Owner visits can make the browser send a form POST to
// the API. Those requests must be refused before reaching a use case.
func TestCrossOriginWritesAreRefused(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"cross-site (Sec-Fetch-Site)", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"same-site but other origin", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"old browser: Origin differs from Host", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"same origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusCreated},
		{"not a browser (curl)", nil, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tailorer := &fakeTailorer{out: sampleOutput(t)}
			headers := map[string]string{"Content-Type": "application/json"}
			for k, v := range tt.headers {
				headers[k] = v
			}

			rec := send(newJobsRouter(tailorer, &fakeJobReader{}), http.MethodPost, "/api/jobs", `{"url": "https://example.com/job"}`, headers)

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want == http.StatusForbidden {
				if tailorer.called {
					t.Error("use case ran for a cross-origin request")
				}
				if got := decode[errorBody](t, rec); got.Error == "" {
					t.Error("refusal is not the usual JSON error")
				}
			}
		})
	}
}

// A JSON body must be declared as JSON. text/plain is one of the types a
// page can send cross-site without the browser asking first (no preflight),
// so refusing it is a second lock against CSRF.
func TestJSONRoutesRequireJSONContentType(t *testing.T) {
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		tailorer := &fakeTailorer{out: sampleOutput(t)}
		h := newJobsRouter(tailorer, &fakeJobReader{})

		jobs := send(h, http.MethodPost, "/api/jobs", `{"url": "https://example.com/job"}`, map[string]string{"Content-Type": ct})
		resume := send(h, http.MethodPut, "/api/resume", validResumeBody, map[string]string{"Content-Type": ct})

		if jobs.Code != http.StatusUnsupportedMediaType || resume.Code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: status = %d (jobs) / %d (resume), want 415", ct, jobs.Code, resume.Code)
		}
		if tailorer.called {
			t.Errorf("Content-Type %q: use case ran", ct)
		}
	}

	ok := send(newTestRouter(), http.MethodPut, "/api/resume", validResumeBody, map[string]string{"Content-Type": "application/json; charset=utf-8"})
	if ok.Code != http.StatusOK {
		t.Errorf("application/json; charset=utf-8: status = %d, want 200", ok.Code)
	}
}
