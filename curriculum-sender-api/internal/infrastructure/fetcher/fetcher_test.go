//go:build integration

package fetcher

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
)

var longJobText = strings.Repeat("Procuramos pessoa desenvolvedora Go com PostgreSQL. ", 10) // > 300 chars

func servePage(t *testing.T, h http.HandlerFunc) job.URL {
	t.Helper()
	srv := httptest.NewServer(h) // a real HTTP server on a random local port
	t.Cleanup(srv.Close)
	u, err := job.ParseURL(srv.URL + "/vaga")
	if err != nil {
		t.Fatalf("parse test URL: %v", err)
	}
	return u
}

func html200(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}
}

func TestFetch_ReadsJobText(t *testing.T) {
	var userAgent string
	u := servePage(t, func(w http.ResponseWriter, r *http.Request) {
		userAgent = r.Header.Get("User-Agent")
		html200("<html><body><nav>menu</nav><main><p>"+longJobText+"</p></main></body></html>")(w, r)
	})

	d, err := local().Fetch(context.Background(), u)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.String() != strings.TrimSpace(longJobText) {
		t.Errorf("description = %q", d.String())
	}
	if !strings.Contains(userAgent, "curriculum-sender") {
		t.Errorf("User-Agent = %q, want it to identify the app", userAgent)
	}
}

func TestFetch_FollowsRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/vaga", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/vaga-nova", http.StatusFound) })
	mux.HandleFunc("/vaga-nova", html200("<p>"+longJobText+"</p>"))
	u := servePage(t, mux.ServeHTTP)

	if _, err := local().Fetch(context.Background(), u); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFetch_Unreadable(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		tweak    func(f *HTTPFetcher)
		wantText string // part of the reason, so the Owner knows why
	}{
		{"not found", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }, nil, "404"},
		{"blocked", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }, nil, "403"},
		{"not HTML", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.7"))
		}, nil, "application/pdf"},
		{"page built by JavaScript (almost no text)", html200(`<html><body><div id="root"></div><script>app()</script></body></html>`), nil, "characters"},
		{"too slow", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			html200("<p>"+longJobText+"</p>")(w, r)
		}, func(f *HTTPFetcher) { f.client.Timeout = 50 * time.Millisecond }, "Timeout"},
		{"too large", html200("<p>" + longJobText + "</p>"), func(f *HTTPFetcher) { f.maxBytes = 100 }, "larger than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := servePage(t, tt.handler)
			f := local()
			if tt.tweak != nil {
				tt.tweak(f)
			}

			_, err := f.Fetch(context.Background(), u)
			if !errors.Is(err, job.ErrUnreadable) {
				t.Fatalf("error = %v, want ErrUnreadable", err)
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantText)
			}
		})
	}
}

// local is the fetcher with the SSRF guard off, so the tests can use
// httptest servers, which listen on 127.0.0.1. Production code uses New.
func local() *HTTPFetcher {
	f := New()
	f.client = &http.Client{Timeout: defaultTimeout}
	return f
}

// The real fetcher refuses internal addresses, even when reached through a
// redirect from a public page.
func TestFetch_RefusesInternalAddresses(t *testing.T) {
	u := servePage(t, html200("<p>"+longJobText+"</p>")) // 127.0.0.1

	_, err := New().Fetch(context.Background(), u)

	if !errors.Is(err, job.ErrUnreadable) || !strings.Contains(err.Error(), "internal") {
		t.Errorf("err = %v, want ErrUnreadable mentioning the internal address", err)
	}
}
