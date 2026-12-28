package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

type fakeInvitations struct {
	err             error
	token, password string
}

func (f *fakeInvitations) InvitedEmail(_ context.Context, token string) (string, error) {
	f.token = token
	return "ada@example.com", f.err
}

func (f *fakeInvitations) Accept(_ context.Context, token, password string) (account.Account, error) {
	f.token, f.password = token, password
	return account.Account{}, f.err
}

func sendInvitation(f *fakeInvitations, path, body string, headers map[string]string) (int, string, http.Header) {
	s := testServices()
	s.Invitations = f
	s.Sessions = &fakeSessionManager{err: account.ErrSessionInvalid} // whoever is invited has no session yet
	h := map[string]string{"Content-Type": "application/json"}
	for k, v := range headers {
		h[k] = v
	}
	rec := send(NewRouter(s, testConfig), "POST", path, body, h)
	return rec.Code, strings.TrimSpace(rec.Body.String()), rec.Header()
}

func TestPostInvitation_SaysWhoIsInvited(t *testing.T) {
	f := &fakeInvitations{}
	code, body, _ := sendInvitation(f, "/api/invitation", `{"token":"SECRET"}`, nil)
	if code != http.StatusOK || body != `{"email":"ada@example.com"}` || f.token != "SECRET" {
		t.Errorf("got %d %s for %q", code, body, f.token)
	}
}

// Accepting does not sign in: that is POST /api/session, with its own checks.
func TestPostInvitationAccept(t *testing.T) {
	f := &fakeInvitations{}
	code, _, header := sendInvitation(f, "/api/invitation/accept", `{"token":"SECRET","password":"cavalo bateria grampo"}`, nil)
	if code != http.StatusNoContent || f.token != "SECRET" || f.password != "cavalo bateria grampo" || header.Get("Set-Cookie") != "" {
		t.Errorf("got %d %v, asked with %+v", code, header, f)
	}
}

func TestPostInvitation_Refused(t *testing.T) {
	const accept = "/api/invitation/accept"
	tests := []struct {
		name, path, body string
		headers          map[string]string
		err              error
		status           int
		code             string
	}{
		{"unknown, used or expired", "/api/invitation", `{"token":"SECRET"}`, nil, account.ErrInvitationInvalid, 404, "invitation_invalid"},
		{"spent meanwhile", accept, `{"token":"SECRET","password":"p"}`, nil, account.ErrInvitationInvalid, 404, "invitation_invalid"},
		{"e-mail taken meanwhile", accept, `{"token":"SECRET","password":"p"}`, nil, account.ErrEmailTaken, 404, "invitation_invalid"},
		{"short", accept, `{"token":"SECRET","password":"p"}`, nil, account.ErrPasswordShort, 422, "password_short"},
		{"long", accept, `{"token":"SECRET","password":"p"}`, nil, account.ErrPasswordLong, 422, "password_long"},
		{"common", accept, `{"token":"SECRET","password":"p"}`, nil, account.ErrPasswordCommon, 422, "password_common"},
		{"unknown field", accept, `{"token":"SECRET","password":"SECRET","x":1}`, nil, nil, 400, `"error"`},
		{"not JSON", accept, `{"token":"SECRET","password":"p"}`, map[string]string{"Content-Type": "text/plain"}, nil, 415, `"error"`},
		{"cross-site", accept, `{"token":"SECRET","password":"p"}`, map[string]string{"Sec-Fetch-Site": "cross-site"}, nil, 403, `"error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeInvitations{err: tt.err}
			code, body, _ := sendInvitation(f, tt.path, tt.body, tt.headers)
			if code != tt.status || !strings.Contains(body, tt.code) || strings.Contains(body, "SECRET") {
				t.Errorf("got %d %s, want %d %s", code, body, tt.status, tt.code)
			}
			if tt.err == nil && f.token != "" {
				t.Error("a refused request reached the use case")
			}
		})
	}
}

type fakeRecoveries struct {
	err                      error
	token, password, address string
}

func (f *fakeRecoveries) RecoveringEmail(_ context.Context, token string) (string, error) {
	f.token = token
	return "ada@example.com", f.err
}

func (f *fakeRecoveries) ResetPassword(_ context.Context, token, password, address string) error {
	f.token, f.password, f.address = token, password, address
	return f.err
}

func TestPostRecovery(t *testing.T) {
	ask := func(f *fakeRecoveries, path, body string) (int, string) {
		s := testServices()
		s.Recoveries = f
		s.Sessions = &fakeSessionManager{err: account.ErrSessionInvalid}
		rec := send(NewRouter(s, testConfig), "POST", path, body, map[string]string{"Content-Type": "application/json"})
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s signed in by itself", path)
		}
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	f := &fakeRecoveries{}
	if code, body := ask(f, "/api/recovery", `{"token":"SECRET"}`); code != 200 || body != `{"email":"ada@example.com"}` || f.token != "SECRET" {
		t.Errorf("got %d %s", code, body)
	}
	if code, _ := ask(f, "/api/recovery/accept", `{"token":"T","password":"cavalo bateria grampo"}`); code != 204 || *f != (fakeRecoveries{nil, "T", "cavalo bateria grampo", "192.0.2.1"}) {
		t.Errorf("got %d, asked with %+v", code, f)
	}
	for err, want := range map[error]string{account.ErrRecoveryInvalid: "recovery_invalid", account.ErrPasswordCommon: "password_common", account.ErrBusy: "busy"} {
		if code, body := ask(&fakeRecoveries{err: err}, "/api/recovery/accept", `{"token":"T","password":"SECRET"}`); code < 400 || !strings.Contains(body, want) || strings.Contains(body, "SECRET") {
			t.Errorf("%v: got %d %s", err, code, body)
		}
	}
}
