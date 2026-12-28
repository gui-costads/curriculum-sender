package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

type fakeSessionManager struct {
	err       error
	owner     owner.ID
	got       application.SignIn
	token     string
	signedOut []string
}

func (f *fakeSessionManager) SignIn(_ context.Context, in application.SignIn) (application.SignedIn, error) {
	f.got = in
	return application.SignedIn{Token: "NEWTOKEN", Email: "ada@example.com"}, f.err
}

func (f *fakeSessionManager) Current(_ context.Context, token string) (application.CurrentSession, error) {
	f.token = token
	return application.CurrentSession{OwnerID: f.owner, Email: "ada@example.com"}, f.err
}

func (f *fakeSessionManager) SignOut(_ context.Context, token, _ string) error {
	f.signedOut = append(f.signedOut, token)
	return f.err
}

func sessionRouter(f *fakeSessionManager) http.Handler {
	s := testServices()
	s.Sessions = f
	return NewRouter(s, testConfig)
}

const signInBody = `{"email":"ada@example.com","password":"cavalo bateria grampo"}`

func TestPostSession(t *testing.T) {
	f := &fakeSessionManager{}
	rec := send(sessionRouter(f), "POST", "/api/session", signInBody, map[string]string{"Content-Type": "application/json", "Cookie": "__Host-session=OLD"})
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"email":"ada@example.com"}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if f.got.Password != "cavalo bateria grampo" || f.got.PreviousToken != "OLD" || f.got.Address != "192.0.2.1" { // httptest's address
		t.Errorf("asked with %+v", f.got)
	}
	c := rec.Result().Cookies()
	if len(c) != 1 || c[0].Name != "__Host-session" || c[0].Value != "NEWTOKEN" || !c[0].HttpOnly || !c[0].Secure ||
		c[0].SameSite != http.SameSiteStrictMode || c[0].Path != "/" || c[0].Domain != "" || c[0].MaxAge != 30*24*60*60 {
		t.Errorf("cookie = %+v", c)
	}
}

func TestPostSession_Refused(t *testing.T) {
	tests := []struct {
		name, body, contentType string
		err                     error
		status                  int
		code, retryAfter        string
	}{
		{"wrong credentials", signInBody, "application/json", account.ErrCredentials, 401, "credentials_invalid", ""},
		{"waiting", signInBody, "application/json", &account.TooManyAttemptsError{RetryAfter: 29*time.Second + time.Millisecond}, 429, "too_many_attempts", "30"},
		{"too busy", signInBody, "application/json", account.ErrBusy, 503, "busy", ""},
		{"not JSON", signInBody, "text/plain", nil, 415, "", ""},
		{"unknown field", `{"email":"a","password":"SECRET","x":1}`, "application/json", nil, 400, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(sessionRouter(&fakeSessionManager{err: tt.err}), "POST", "/api/session", tt.body, map[string]string{"Content-Type": tt.contentType})
			if rec.Code != tt.status || decodeError(t, rec).Code != tt.code || rec.Header().Get("Retry-After") != tt.retryAfter {
				t.Errorf("got %d %s, Retry-After %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
			}
			if len(rec.Result().Cookies()) != 0 || strings.Contains(rec.Body.String(), "SECRET") {
				t.Errorf("a refusal must set no cookie and repeat nothing: %v %s", rec.Header(), rec.Body)
			}
		})
	}
}

// Another site must not sign the person in to someone else's account.
func TestSession_CrossSiteRefused(t *testing.T) {
	for _, method := range []string{"POST", "DELETE"} {
		f := &fakeSessionManager{}
		rec := send(sessionRouter(f), method, "/api/session", signInBody, map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"})
		if rec.Code != http.StatusForbidden || f.got.Email != "" || len(f.signedOut) != 0 {
			t.Errorf("%s: got %d", method, rec.Code)
		}
	}
}

func TestGetSession(t *testing.T) {
	f := &fakeSessionManager{}
	rec := send(sessionRouter(f), "GET", "/api/session", "", map[string]string{"Cookie": "__Host-session=TOKEN"})
	if rec.Code != http.StatusOK || f.token != "TOKEN" || !strings.Contains(rec.Body.String(), "ada@example.com") {
		t.Errorf("got %d %s for %q", rec.Code, rec.Body, f.token)
	}
	f = &fakeSessionManager{err: account.ErrSessionInvalid}
	rec = send(sessionRouter(f), "GET", "/api/session", "", nil)
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "signed_out" {
		t.Errorf("without a session: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteSession(t *testing.T) {
	f := &fakeSessionManager{}
	rec := send(sessionRouter(f), "DELETE", "/api/session", "", map[string]string{"Cookie": "__Host-session=TOKEN"})
	c := rec.Result().Cookies()
	if rec.Code != http.StatusNoContent || len(f.signedOut) != 1 || f.signedOut[0] != "TOKEN" || len(c) != 1 || c[0].MaxAge >= 0 || c[0].Value != "" {
		t.Errorf("got %d, signed out %v, cookies %v", rec.Code, f.signedOut, c)
	}
}

func TestClientAddress(t *testing.T) {
	for remote, want := range map[string]string{
		"203.0.113.7:5000":            "203.0.113.7",
		"[::ffff:203.0.113.7]:5000":   "203.0.113.7",
		"[2001:db8:1:2:3:4:5:6]:5000": "2001:db8:1:2::/64", // one connection owns the whole /64
		"[fe80::1%eth0]:5000":         "fe80::/64",
		"garbage":                     "unknown",
	} {
		r := &http.Request{RemoteAddr: remote, Header: http.Header{"X-Forwarded-For": {"198.51.100.1"}}}
		if got := clientAddress(r); got != want {
			t.Errorf("clientAddress(%s) = %q, want %q", remote, got, want)
		}
	}
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) (body errorBody) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("not an error body: %s", rec.Body)
	}
	return body
}
