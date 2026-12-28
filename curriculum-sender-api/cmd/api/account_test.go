//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
)

// "My account" from the route to PostgreSQL: each change and what it ends.
func TestAccount(t *testing.T) {
	db := isolationDB(t)
	signUp(t, db, "ada")
	signUp(t, db, "bia")
	h := newHandler(db, llm.New(llm.DefaultModel), testBox, api.Config{AllowedHosts: []string{"example.com"}})
	ada, key, _ := firstSignIn(t, h, "ada@example.com", "cavalo bateria ada")
	bia, _, _ := firstSignIn(t, h, "bia@example.com", "cavalo bateria bia")
	want := func(rec *httptest.ResponseRecorder, status int, text string) *httptest.ResponseRecorder {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), text) {
			t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, text)
		}
		return rec
	}
	recoveryCodes := func(rec *httptest.ResponseRecorder) (codes []string) {
		t.Helper()
		var b struct{ RecoveryCodes []string }
		if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || len(b.RecoveryCodes) != 10 {
			t.Fatalf("codes: %d %s", rec.Code, rec.Body)
		}
		return b.RecoveryCodes
	}
	signIn := func(pass, code string) *http.Cookie {
		t.Helper()
		half := want(request(h, "POST", "/api/session", `{"email":"ada@example.com","password":"`+pass+`"}`), 200, "")
		return want(request(h, "POST", "/api/session/code", `{"code":"`+code+`"}`, half.Result().Cookies()[0]), 200, "").Result().Cookies()[0]
	}
	confirm := func(pass, code string) string { return `{"password":"` + pass + `","code":"` + code + `"}` }

	// New recovery codes, confirmed with the app's next code; then one of
	// them opens a second browser.
	codes := recoveryCodes(request(h, "POST", "/api/account/recovery-codes", confirm("cavalo bateria ada", appCode(t, key, 1)), ada))
	other := signIn("cavalo bateria ada", codes[0])
	want(request(h, "GET", "/api/account", "", ada), 200, `"recoveryCodesLeft":9`)
	if body := want(request(h, "GET", "/api/account", "", ada), 200, "ada@").Body.String(); strings.Count(body, `"lastUsedAt"`) != 2 || strings.Contains(body, "bia") {
		t.Errorf("account = %s", body)
	}

	// Changing the password ends the other browser, not this one.
	want(request(h, "POST", "/api/account/password", `{"password":"wrong","newPassword":"girafa telhado violino"}`, ada), 401, "credentials_invalid")
	want(request(h, "POST", "/api/account/password", `{"password":"cavalo bateria ada","newPassword":"girafa telhado violino"}`, ada), 204, "")
	want(request(h, "GET", "/api/account", "", other), 401, "signed_out")
	want(request(h, "GET", "/api/account", "", ada), 200, "password_changed")
	want(request(h, "POST", "/api/session", `{"email":"ada@example.com","password":"cavalo bateria ada"}`), 401, "credentials_invalid")

	// Another app: the old one and its codes stop working.
	var setup struct{ Key string }
	rec := want(request(h, "POST", "/api/account/second-factor", confirm("girafa telhado violino", codes[1]), ada), 200, "qr")
	if err := json.Unmarshal(rec.Body.Bytes(), &setup); err != nil {
		t.Fatal(err)
	}
	fresh := recoveryCodes(request(h, "POST", "/api/account/second-factor/activation", `{"code":"`+appCode(t, setup.Key, 0)+`"}`, ada))
	want(request(h, "POST", "/api/account/recovery-codes", confirm("girafa telhado violino", codes[2]), ada), 401, "code_invalid")

	other = signIn("girafa telhado violino", appCode(t, setup.Key, 1))
	want(request(h, "DELETE", "/api/account/sessions", "", ada), 204, "")
	want(request(h, "GET", "/api/account", "", other), 401, "signed_out")

	// Deleting: a recovery code that does not exist deletes nothing.
	for _, c := range []*http.Cookie{ada, bia} {
		want(request(h, "PUT", "/api/resume", `{"name":"X","education":[{"institution":"U","degree":"D"}]}`, c), 200, "")
	}
	want(request(h, "POST", "/api/account/deletion", confirm("girafa telhado violino", "ABCD-EFGH-IJKL-MNOP"), ada), 401, "code_invalid")
	want(request(h, "GET", "/api/resume", "", ada), 200, "")
	rec = want(request(h, "POST", "/api/account/deletion", confirm("girafa telhado violino", fresh[0]), ada), 204, "")
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("cookies = %v, want the session's removed", c)
	}
	want(request(h, "GET", "/api/resume", "", ada), 401, "signed_out")
	want(request(h, "GET", "/api/resume", "", bia), 200, "")
	want(request(h, "POST", "/api/session", `{"email":"ada@example.com","password":"girafa telhado violino"}`), 401, "credentials_invalid")
	signUp(t, db, "ada") // the e-mail is free again
}
