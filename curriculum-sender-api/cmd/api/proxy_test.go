//go:build integration

package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
)

// The published setup: HTTPS at a proxy, plain HTTP from it to the API. Real
// connections, so the cookies, the Host check and the CSRF protection see
// what they see in production.
func TestPublishedBehindAnHTTPSProxy(t *testing.T) {
	db := isolationDB(t)
	signUp(t, db, "ada")
	proxies, err := api.ParseProxies([]string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	backend := httptest.NewServer(newHandler(db, llm.New(llm.DefaultModel), testBox, api.Config{
		AllowedHosts: []string{"cv.example.com"}, TrustedProxies: proxies,
	}))
	defer backend.Close()
	target, _ := url.Parse(backend.URL)
	visitor := "203.0.113.7"
	proxy := httptest.NewTLSServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host
		// The visitor's own header is kept, as nginx does: the worst case.
		r.Out.Header.Set("X-Forwarded-For", "198.51.100.1, "+visitor)
	}})
	defer proxy.Close()

	jar, _ := cookiejar.New(nil)
	client := proxy.Client()
	client.Jar = jar
	transport := client.Transport.(*http.Transport)
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	send := func(method, path, body, origin string) int {
		t.Helper()
		req, _ := http.NewRequest(method, proxy.URL+path, strings.NewReader(body))
		req.Host = "cv.example.com"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	const own = "https://cv.example.com"
	right := `{"email":"ada@example.com","password":"cavalo bateria ada"}`
	if got := send("POST", "/api/session", right, "https://evil.example"); got != http.StatusForbidden {
		t.Errorf("from another site = %d, want 403", got)
	}
	if got := send("POST", "/api/session", right, own); got != http.StatusOK {
		t.Errorf("signing in through the proxy = %d", got)
	}
	// One visitor's mistakes make only that visitor wait.
	last := 0
	for i := range 21 { // a different e-mail each time: it is the address that has to wait
		last = send("POST", "/api/session", fmt.Sprintf(`{"email":"x%d@example.com","password":"wrong"}`, i), own)
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("after many mistakes = %d, want 429", last)
	}
	visitor = "203.0.113.8"
	if got := send("POST", "/api/session", right, own); got != http.StatusOK {
		t.Errorf("someone else = %d: a stranger's mistakes made everybody wait", got)
	}
}
