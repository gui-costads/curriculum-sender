package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

type fakeProfileManager struct {
	calls []string
	me    application.Me
	err   error
}

func (f *fakeProfileManager) did(me application.Me, what ...string) error {
	f.me = me
	f.calls = append(f.calls, strings.Join(what, " "))
	return f.err
}
func (f *fakeProfileManager) Get(_ context.Context, me application.Me) (account.Profile, error) {
	return account.Profile{}, f.did(me, "get")
}
func (f *fakeProfileManager) ChangePassword(_ context.Context, me application.Me, p, n string) error {
	return f.did(me, "password", p, n)
}
func (f *fakeProfileManager) OfferSecondFactor(_ context.Context, me application.Me, c application.Confirmation) (application.SecondFactorSetup, error) {
	return application.SecondFactorSetup{Key: "KEY"}, f.did(me, "offer", c.Password, c.Code)
}
func (f *fakeProfileManager) ActivateSecondFactor(_ context.Context, me application.Me, code string) ([]string, error) {
	return []string{"A"}, f.did(me, "activate", code)
}
func (f *fakeProfileManager) NewRecoveryCodes(_ context.Context, me application.Me, c application.Confirmation) ([]string, error) {
	return []string{"A"}, f.did(me, "codes", c.Password, c.Code)
}
func (f *fakeProfileManager) EndOtherSessions(_ context.Context, me application.Me) error {
	return f.did(me, "end")
}
func (f *fakeProfileManager) Delete(_ context.Context, me application.Me, c application.Confirmation) error {
	return f.did(me, "delete", c.Password, c.Code)
}

func TestAccountRoutes(t *testing.T) {
	const both = `{"password":"p","code":"c"}`
	for _, tt := range []struct {
		method, path, body, call string
		status                   int
		answer                   string
	}{
		{"GET", "/api/account", "", "get", 200, `"sessions":[],"events":[]`},
		{"POST", "/api/account/password", `{"password":"p","newPassword":"n"}`, "password p n", 204, ""},
		{"POST", "/api/account/second-factor", both, "offer p c", 200, `{"key":"KEY","qr":`},
		{"POST", "/api/account/second-factor/activation", `{"code":"c"}`, "activate c", 200, `{"recoveryCodes":["A"]}`},
		{"POST", "/api/account/recovery-codes", both, "codes p c", 200, `{"recoveryCodes":["A"]}`},
		{"DELETE", "/api/account/sessions", "", "end", 204, ""},
		{"POST", "/api/account/deletion", both, "delete p c", 204, ""},
	} {
		f := &fakeProfileManager{}
		s := testServices()
		s.Profiles = f
		headers := map[string]string{"Content-Type": "application/json", "Cookie": "__Host-session=TOKEN"}
		rec := send(NewRouter(s, testConfig), tt.method, tt.path, tt.body, headers)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.answer) || !slices.Equal(f.calls, []string{tt.call}) || f.me.Token != "TOKEN" || f.me.Address == "" {
			t.Errorf("%s %s = %d %s, calls %v as %+v", tt.method, tt.path, rec.Code, rec.Body, f.calls, f.me)
		}
		// Refused: the session's cookie stays.
		f.err = account.ErrCredentials
		rec = send(NewRouter(s, testConfig), tt.method, tt.path, tt.body, headers)
		if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s refused = %d, cookies %v", tt.path, rec.Code, rec.Result().Cookies())
		}
		s.Sessions = &fakeSessionManager{err: account.ErrSessionInvalid}
		f.calls = nil
		if rec = send(NewRouter(s, testConfig), tt.method, tt.path, tt.body, headers); rec.Code != 401 || len(f.calls) != 0 {
			t.Errorf("%s without a session = %d, calls %v", tt.path, rec.Code, f.calls)
		}
	}
}
