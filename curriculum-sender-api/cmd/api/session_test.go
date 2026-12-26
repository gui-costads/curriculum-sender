//go:build integration

package main

import (
	"context"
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

// The whole path with real pieces: invitation, password, cookie, session.
func TestSession_FromInvitationToSignOut(t *testing.T) {
	db := isolationDB(t)
	signUp(t, db, "ada")
	signUp(t, db, "bia")
	h := newHandler(db, llm.New(llm.DefaultModel), api.Config{AllowedHosts: []string{"example.com"}})
	call := func(method, body string, c *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/session", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	signIn := func(who, pass string) *httptest.ResponseRecorder {
		return call("POST", `{"email":"`+who+`@example.com","password":"`+pass+`"}`, nil)
	}

	ada, bia := signIn("ada", "cavalo bateria ada"), signIn("bia", "cavalo bateria bia")
	if ada.Code != 200 || bia.Code != 200 {
		t.Fatalf("signing in: %d %s, %d %s", ada.Code, ada.Body, bia.Code, bia.Body)
	}
	cookie := ada.Result().Cookies()[0]
	if rec := call("GET", "", cookie); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ada@") {
		t.Errorf("Ada's session = %d %s", rec.Code, rec.Body)
	}
	if rec := call("DELETE", "", cookie); rec.Code != 204 {
		t.Errorf("signing out = %d %s", rec.Code, rec.Body)
	}
	if rec := call("GET", "", cookie); rec.Code != 401 {
		t.Errorf("the cookie still works after signing out: %d", rec.Code)
	}
	if rec := call("GET", "", bia.Result().Cookies()[0]); rec.Code != 200 || !strings.Contains(rec.Body.String(), "bia@") {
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
	h := newHandler(db, llm.New(llm.DefaultModel), api.Config{AllowedHosts: []string{"example.com"}})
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
		{"signing in", "/api/session", `{"email":"ada@example.com","password":"cavalo bateria ada"}`, 200, "ada@example.com"},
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
