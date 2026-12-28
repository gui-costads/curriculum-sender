//go:build integration

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/password"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
)

// The limit from the route to PostgreSQL, with a fake Claude whose answers
// cost US$ 0.60 each and are useless (cut off): they count all the same.
func TestMonthlyLimit(t *testing.T) {
	calls := 0
	claude := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"claude-haiku-5-5","type":"model","display_name":"x","created_at":"2026-01-01T00:00:00Z"}`)
			return
		}
		calls++
		io.WriteString(w, `{"id":"m","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],
			"stop_reason":"max_tokens","usage":{"input_tokens":0,"output_tokens":1200000}}`)
	}))
	defer claude.Close()
	db := isolationDB(t)
	signUp(t, db, "ada")
	signUp(t, db, "bia")
	h := newHandler(db, llm.New("claude-haiku-5-5", option.WithBaseURL(claude.URL), option.WithAPIKey("test")), testBox,
		api.Config{AllowedHosts: []string{"example.com"}})
	ada, _, _ := firstSignIn(t, h, "ada@example.com", "cavalo bateria ada")
	bia, _, _ := firstSignIn(t, h, "bia@example.com", "cavalo bateria bia")
	for _, c := range []*http.Cookie{ada, bia} {
		if rec := request(h, "PUT", "/api/resume", `{"name":"X","education":[{"institution":"U","degree":"D"}]}`, c); rec.Code != 200 {
			t.Fatalf("resume: %d %s", rec.Code, rec.Body)
		}
	}
	const job = `{"url":"https://jobs.example.com/1","description":"text"}`
	ask := func(who *http.Cookie, path string, want int, code string) {
		t.Helper()
		if rec := request(h, "POST", path, job, who); rec.Code != want || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%s = %d %s, want %d %s", path, rec.Code, rec.Body, want, code)
		}
	}
	ask(ada, "/api/jobs/questions", 502, "questions_failed")
	ask(ada, "/api/jobs", 502, "tailor_failed") // US$ 1.20: the last one went over
	ask(ada, "/api/jobs/questions", 429, "spending_limit_reached")
	ask(ada, "/api/jobs", 429, "spending_limit_reached")
	if calls != 2 {
		t.Errorf("Claude was called %d times, want 2", calls)
	}
	if rec := request(h, "GET", "/api/llm/status", "", ada); rec.Code != 429 {
		t.Errorf("status = %d %s", rec.Code, rec.Body)
	}
	if rec := request(h, "GET", "/api/usage/monthly", "", ada); !strings.Contains(rec.Body.String(), `"spentMicroUsd":1200000,"limitMicroUsd":1000000`) {
		t.Errorf("usage = %s", rec.Body)
	}
	if rec := request(h, "GET", "/api/llm/status", "", bia); rec.Code != 200 {
		t.Errorf("Ada's limit reached Bia: %d %s", rec.Code, rec.Body)
	}
	if rec := request(h, "GET", "/api/usage/monthly", "", bia); !strings.Contains(rec.Body.String(), `"spentMicroUsd":0`) {
		t.Errorf("Bia sees Ada's spending: %s", rec.Body)
	}

	accounts := application.NewAccountService(postgres.NewAccountRepository(db), password.Argon2id{}, time.Now)
	if err := accounts.SetMonthlyLimit(context.Background(), "ada@example.com", "1.50"); err != nil {
		t.Fatal(err)
	}
	ask(ada, "/api/jobs/questions", 502, "questions_failed")
	if err := accounts.SetMonthlyLimit(context.Background(), "bia@example.com", "0"); err != nil {
		t.Fatal(err)
	}
	ask(bia, "/api/jobs/questions", 429, "spending_limit_reached")
}
