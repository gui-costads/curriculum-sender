//go:build integration

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

// isolationDB is a schema of its own in the test database: the postgres
// package's tests run at the same time and empty their tables.
func isolationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL_TEST")
	if !strings.HasPrefix(url, "postgres") {
		t.Fatal("DATABASE_URL_TEST is not set")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "api_isolation"
	ctx := context.Background()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec(ctx, `DROP SCHEMA IF EXISTS api_isolation CASCADE`)
		db.Close()
	})
	if _, err := db.Exec(ctx, `DROP SCHEMA IF EXISTS api_isolation CASCADE; CREATE SCHEMA api_isolation`); err != nil {
		t.Fatal(err)
	}
	if err := postgres.Migrate(ctx, db, migrations.FS, ""); err != nil {
		t.Fatal(err)
	}
	return db
}

// The whole API, from the route to PostgreSQL, with two Owners: Bia tries
// every route that takes or returns Ada's data. What is Ada's must look like
// it does not exist (404), never "forbidden", which would confirm it does.
func TestRoutes_AnotherOwnersDataDoesNotExist(t *testing.T) {
	db := isolationDB(t)
	ctx := context.Background()
	ada, bia := signUp(t, db, "ada"), signUp(t, db, "bia")
	h := newHandler(db, llm.New(llm.DefaultModel), api.Config{AllowedHosts: []string{"example.com"}})
	cookies := map[owner.ID]*http.Cookie{} // each one's session, as the browser keeps it
	as := func(id owner.ID, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if c := cookies[id]; c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for id, who := range map[owner.ID]string{ada: "ada", bia: "bia"} {
		rec := as(id, "POST", "/api/session", `{"email":"`+who+`@example.com","password":"cavalo bateria `+who+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s signing in: %d %s", who, rec.Code, rec.Body)
		}
		cookies[id] = rec.Result().Cookies()[0]
	}

	const adasResume = `{"name":"Ada Lovelace","experiences":[{"company":"SecretCorp","role":"Dev","startDate":"2024-01","endDate":null,"highlights":["Built X"]}]}`
	if rec := as(ada, "PUT", "/api/resume", adasResume); rec.Code != http.StatusOK {
		t.Fatalf("Ada's resume: %d %s", rec.Code, rec.Body)
	}
	if rec := as(ada, "PUT", "/api/coverage/ignored-terms", `{"terms":["SecretCorp"]}`); rec.Code != http.StatusOK {
		t.Fatalf("Ada's terms: %d %s", rec.Code, rec.Body)
	}
	u, err := job.ParseURL("https://jobs.example.com/1")
	if err != nil {
		t.Fatal(err)
	}
	posting := job.NewPosting(u, "Dev", "SecretCorp", time.Now())
	const tailoredID = "6f1c3e1a-0000-4000-8000-000000000061"
	start, _ := resume.ParseYearMonth("2024-01")
	tailored, err := tailoring.RestoreTailoredResume(tailoredID, string(posting.ID()), 1, "Go developer at SecretCorp", tailoring.Content{
		Name: "Ada Lovelace",
		Experiences: []tailoring.Experience{{Company: "SecretCorp", Role: "Dev", Period: resume.Period{Start: start},
			Highlights: []tailoring.Highlight{{Text: "Built X"}}}},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	asAda := owner.NewContext(ctx, ada)
	if err := postgres.NewJobRepository(db).Save(asAda, posting); err != nil {
		t.Fatal(err)
	}
	if err := postgres.NewTailoredResumeRepository(db).Save(asAda, tailored); err != nil {
		t.Fatal(err)
	}

	jobPath := "/api/jobs/" + string(posting.ID())
	additions := `{"skills":["Go"],"highlights":[]}`
	question := `{"messages":[{"role":"user","text":"Why?"}]}`
	// Everything here ends before Claude is called: no request leaves.
	check := func(when string, resumeStatus int) {
		t.Helper()
		tests := []struct {
			method, path, body string
			want               int
		}{
			{"GET", "/api/resume", "", resumeStatus},
			{"GET", "/api/resume/versions/2", "", http.StatusNotFound},
			{"GET", "/api/jobs", "", http.StatusOK},
			{"GET", jobPath, "", http.StatusNotFound},
			{"POST", jobPath + "/tailored-resumes/" + tailoredID + "/cover-letters", "{}", http.StatusNotFound},
			{"POST", jobPath + "/tailored-resumes/" + tailoredID + "/chat", question, http.StatusNotFound},
			{"GET", "/api/coverage/ignored-terms", "", http.StatusOK},
			{"GET", "/api/usage/monthly", "", http.StatusOK},
		}
		for _, tt := range tests {
			rec := as(bia, tt.method, tt.path, tt.body)
			name := fmt.Sprintf("%s: %s %s", when, tt.method, tt.path)
			if rec.Code != tt.want {
				t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body, tt.want)
			}
			if body := rec.Body.String(); strings.Contains(body, "Ada") || strings.Contains(body, "SecretCorp") || strings.Contains(body, `"month":`) {
				t.Errorf("%s shows Ada's data: %s", name, body)
			}
		}
	}

	check("before Bia saves", http.StatusNotFound)
	// Routes that start from the active resume find none of Bia's, not Ada's.
	for path, body := range map[string]string{
		"/api/resume/additions": additions,
		"/api/jobs":             `{"url":"https://jobs.example.com/1","description":"text"}`,
		"/api/jobs/questions":   `{"url":"https://jobs.example.com/1","description":"text"}`,
	} {
		if rec := as(bia, "POST", path, body); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d %s, want 404 (no resume)", path, rec.Code, rec.Body)
		}
	}
	// Bia's first resume is version 1, whatever Ada has.
	rec := as(bia, "PUT", "/api/resume", `{"name":"Bia","education":[{"institution":"UFMA","degree":"CS"}]}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Errorf("Bia's first save = %d %s, want version 1", rec.Code, rec.Body)
	}
	check("after Bia saves", http.StatusOK)
	if rec := as(bia, "GET", "/api/resume/versions/1", ""); strings.Contains(rec.Body.String(), "Ada") {
		t.Errorf("version 1 is Ada's: %s", rec.Body)
	}
	if rec := as(bia, "PUT", "/api/coverage/ignored-terms", `{"terms":[]}`); rec.Code != http.StatusOK {
		t.Errorf("Bia's terms: %d %s", rec.Code, rec.Body)
	}

	// And Ada still has everything.
	if rec := as(ada, "GET", jobPath, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tailoredID) {
		t.Errorf("Ada's job = %d %s", rec.Code, rec.Body)
	}
	if rec := as(ada, "GET", "/api/coverage/ignored-terms", ""); !strings.Contains(rec.Body.String(), "SecretCorp") {
		t.Errorf("Ada's terms were changed: %s", rec.Body)
	}
}
