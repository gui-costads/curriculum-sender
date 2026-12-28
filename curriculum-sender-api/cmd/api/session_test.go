//go:build integration

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/password"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
)

// signUp invites and accepts, as the command and the invitation screen do.
func signUp(t *testing.T, db *pgxpool.Pool, who string) owner.ID {
	t.Helper()
	ctx := context.Background()
	accounts := application.NewAccountService(postgres.NewAccountRepository(db), password.Argon2id{}, time.Now)
	inv, err := accounts.Invite(ctx, who+"@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	a, err := accounts.Accept(ctx, inv.Token, "cavalo bateria "+who)
	if err != nil {
		t.Fatal(err)
	}
	return a.OwnerID()
}

var testBox, _ = secretbox.New(secretbox.NewKey())

// request sends JSON with the cookies given, as a browser does.
func request(h http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// appCode is what an authenticator app shows for key, steps of 30 s from now.
func appCode(t *testing.T, key string, steps int64) string {
	t.Helper()
	secret, err := base32.StdEncoding.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, secret)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(time.Now().Unix()/30+steps)))
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1000000)
}

// firstSignIn goes through both steps and returns the session's cookie, the
// app's key and the answer to the second step.
func firstSignIn(t *testing.T, h http.Handler, email, pass string) (*http.Cookie, string, *httptest.ResponseRecorder) {
	t.Helper()
	rec := request(h, "POST", "/api/session", `{"email":"`+email+`","password":"`+pass+`"}`)
	var body struct{ Setup struct{ Key string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != 200 || err != nil || body.Setup.Key == "" {
		t.Fatalf("%s, password: %d %s", email, rec.Code, rec.Body)
	}
	rec = request(h, "POST", "/api/session/code", `{"code":"`+appCode(t, body.Setup.Key, 0)+`"}`, rec.Result().Cookies()[0])
	if rec.Code != 200 {
		t.Fatalf("%s, code: %d %s", email, rec.Code, rec.Body)
	}
	return rec.Result().Cookies()[0], body.Setup.Key, rec
}

// The whole path with real pieces: invitation, password, code, cookie, session.
func TestSession_FromInvitationToSignOut(t *testing.T) {
	db := isolationDB(t)
	signUp(t, db, "ada")
	signUp(t, db, "bia")
	h := newHandler(db, llm.New(llm.DefaultModel), testBox, api.Config{AllowedHosts: []string{"example.com"}})
	call := func(method, body string, c *http.Cookie) *httptest.ResponseRecorder {
		return request(h, method, "/api/session", body, c)
	}
	signIn := func(who, pass string) *httptest.ResponseRecorder {
		return request(h, "POST", "/api/session", `{"email":"`+who+`@example.com","password":"`+pass+`"}`)
	}

	cookie, key, _ := firstSignIn(t, h, "ada@example.com", "cavalo bateria ada")
	biaCookie, _, _ := firstSignIn(t, h, "bia@example.com", "cavalo bateria bia")
	// The first cookie opens nothing, under its own name or the session's.
	half := signIn("ada", "cavalo bateria ada").Result().Cookies()[0]
	for _, name := range []string{half.Name, cookie.Name} {
		if rec := request(h, "GET", "/api/jobs", "", &http.Cookie{Name: name, Value: half.Value}); rec.Code != 401 {
			t.Errorf("the password alone opened /api/jobs (%s): %d", name, rec.Code)
		}
	}
	if rec := request(h, "POST", "/api/session/code", `{"code":"`+appCode(t, key, 0)+`"}`, half); rec.Code != 401 || !strings.Contains(rec.Body.String(), "code_invalid") {
		t.Errorf("a code used a second time: %d %s", rec.Code, rec.Body)
	}
	if rec := request(h, "POST", "/api/session/code", `{"code":"`+appCode(t, key, 1)+`"}`, half); rec.Code != 200 || strings.Contains(rec.Body.String(), "recoveryCodes") {
		t.Errorf("the next code: %d %s", rec.Code, rec.Body)
	}
	if rec := call("GET", "", cookie); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ada@") {
		t.Errorf("Ada's session = %d %s", rec.Code, rec.Body)
	}
	if rec := call("DELETE", "", cookie); rec.Code != 204 {
		t.Errorf("signing out = %d %s", rec.Code, rec.Body)
	}
	if rec := call("GET", "", cookie); rec.Code != 401 {
		t.Errorf("the cookie still works after signing out: %d", rec.Code)
	}
	if rec := call("GET", "", biaCookie); rec.Code != 200 || !strings.Contains(rec.Body.String(), "bia@") {
		t.Errorf("Bia's session = %d %s", rec.Code, rec.Body)
	}

	unknown := signIn("caio", "cavalo bateria caio")
	for i := range 5 {
		rec := signIn("ada", "cavalo bateria bia") // someone else's password
		if rec.Code != 401 || rec.Body.String() != unknown.Body.String() {
			t.Errorf("mistake %d = %d %s, want the same answer as an unknown e-mail (%s)", i+1, rec.Code, rec.Body, unknown.Body)
		}
	}
	if rec := signIn("ada", "cavalo bateria ada"); rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("after 5 mistakes = %d %s, want 429 with Retry-After", rec.Code, rec.Body)
	}
}

// The invitation screen's two calls, then signing in, against PostgreSQL.
func TestInvitation_AcceptedThroughTheAPI(t *testing.T) {
	db := isolationDB(t)
	accounts := application.NewAccountService(postgres.NewAccountRepository(db), password.Argon2id{}, time.Now)
	inv, err := accounts.Invite(context.Background(), "ada@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(db, llm.New(llm.DefaultModel), testBox, api.Config{AllowedHosts: []string{"example.com"}})
	token := `{"token":"` + inv.Token + `"`
	steps := []struct {
		name, path, body string
		status           int
		contains         string
	}{
		{"who is invited", "/api/invitation", token + `}`, 200, "ada@example.com"},
		{"weak password keeps the invitation", "/api/invitation/accept", token + `,"password":"senha1234567"}`, 422, "password_common"},
		{"accepting", "/api/invitation/accept", token + `,"password":"cavalo bateria ada"}`, 204, ""},
		{"only once", "/api/invitation/accept", token + `,"password":"cavalo bateria ada"}`, 404, "invitation_invalid"},
		{"nor read again", "/api/invitation", token + `}`, 404, "invitation_invalid"},
		{"signing in", "/api/session", `{"email":"ada@example.com","password":"cavalo bateria ada"}`, 200, "\"setup\""},
	}
	for _, s := range steps {
		req := httptest.NewRequest("POST", s.path, strings.NewReader(s.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != s.status || !strings.Contains(rec.Body.String(), s.contains) {
			t.Errorf("%s = %d %s, want %d %s", s.name, rec.Code, rec.Body, s.status, s.contains)
		}
	}
}

// Losing the password, then everything: the link, the new password and the
// second factor, against PostgreSQL.
func TestRecovery_ThroughTheAPI(t *testing.T) {
	db := isolationDB(t)
	signUp(t, db, "ada")
	h := newHandler(db, llm.New(llm.DefaultModel), testBox, api.Config{AllowedHosts: []string{"example.com"}})
	session, key, first := firstSignIn(t, h, "ada@example.com", "cavalo bateria ada")
	var codes struct{ RecoveryCodes []string }
	if err := json.Unmarshal(first.Body.Bytes(), &codes); err != nil || len(codes.RecoveryCodes) != 10 {
		t.Fatalf("recovery codes: %s, %v", first.Body, err)
	}
	accounts := application.NewAccountService(postgres.NewAccountRepository(db), password.Argon2id{}, time.Now)
	reset := func(removeFactor bool, pass string) {
		t.Helper()
		link, err := accounts.Recover(context.Background(), "ada@example.com", removeFactor)
		if err != nil {
			t.Fatal(err)
		}
		if rec := request(h, "POST", "/api/recovery", `{"token":"`+link.Token+`"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ada@") {
			t.Errorf("whose link: %d %s", rec.Code, rec.Body)
		}
		body := `{"token":"` + link.Token + `","password":"` + pass + `"}`
		for _, want := range []int{204, 404} { // only once
			if rec := request(h, "POST", "/api/recovery/accept", body); rec.Code != want {
				t.Errorf("accepting = %d %s, want %d", rec.Code, rec.Body, want)
			}
		}
	}
	password := func(pass string) *httptest.ResponseRecorder {
		return request(h, "POST", "/api/session", `{"email":"ada@example.com","password":"`+pass+`"}`)
	}

	reset(false, "grampo lua ada")
	if rec := request(h, "GET", "/api/session", "", session); rec.Code != 401 {
		t.Errorf("the old session survived: %d", rec.Code)
	}
	if rec := password("cavalo bateria ada"); rec.Code != 401 {
		t.Errorf("the old password works: %d", rec.Code)
	}
	rec := password("grampo lua ada")
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "setup") {
		t.Fatalf("the link alone must not replace the second factor: %d %s", rec.Code, rec.Body)
	}
	if rec := request(h, "POST", "/api/session/code", `{"code":"`+codes.RecoveryCodes[0]+`"}`, rec.Result().Cookies()[0]); rec.Code != 200 {
		t.Errorf("recovery code: %d %s", rec.Code, rec.Body)
	}

	reset(true, "outra frase ada")
	if _, newKey, _ := firstSignIn(t, h, "ada@example.com", "outra frase ada"); newKey == key {
		t.Error("the old secret came back")
	}
}
