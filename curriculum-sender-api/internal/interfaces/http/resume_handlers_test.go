package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
)

var testNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// testServices has a real ResumeService (in-memory) and fakes for the rest;
// each test replaces the fake it needs.
func testServices() Services {
	return Services{
		Resumes:  application.NewResumeService(memory.NewResumeRepository(), func() time.Time { return testNow }),
		Importer: &fakeImporter{},
		Tailor:   &fakeTailorer{},
		Jobs:     &fakeJobReader{},
		Sessions: &fakeSessionManager{owner: owner.NewID()}, // signed in
	}
}

func newTestRouter() http.Handler { return NewRouter(testServices(), testConfig) }

const validResumeBody = `{
  "name": "Ada Lovelace",
  "skills": ["Go"],
  "experiences": [{ "company": "Analytical Engines", "role": "Backend Developer",
                    "startDate": "2022-01", "endDate": null, "highlights": ["Built the API"] }]
}`

type versionBody struct {
	Version   int             `json:"version"`
	CreatedAt time.Time       `json:"createdAt"`
	Resume    json.RawMessage `json:"resume"`
}

type errorBody struct {
	Code    string   `json:"code"`
	Error   string   `json:"error"`
	Details []string `json:"details"`
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json") // JSON routes refuse undeclared bodies
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not the expected JSON: %v\n%s", err, rec.Body.String())
	}
	return v
}

func TestPutResume_CreatesVersion(t *testing.T) {
	h := newTestRouter()

	rec := do(t, h, http.MethodPut, "/api/resume", validResumeBody)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	got := decode[versionBody](t, rec)
	if got.Version != 1 || !got.CreatedAt.Equal(testNow) {
		t.Errorf("version/createdAt = %d/%v, want 1/%v", got.Version, got.CreatedAt, testNow)
	}
	if !strings.Contains(string(got.Resume), `"name":"Ada Lovelace"`) {
		t.Errorf("resume = %s, want it to contain the saved name", got.Resume)
	}
}

func TestPutResume_SecondPutCreatesVersionTwo(t *testing.T) {
	h := newTestRouter()
	do(t, h, http.MethodPut, "/api/resume", validResumeBody)

	rec := do(t, h, http.MethodPut, "/api/resume", validResumeBody)

	if got := decode[versionBody](t, rec); got.Version != 2 {
		t.Errorf("version = %d, want 2", got.Version)
	}
}

func TestPutResume_ClientErrors(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantDetail string // a substring expected in one of the details ("" = no check)
	}{
		{"malformed JSON", `{"name": `, http.StatusBadRequest, ""},
		{"unknown field", `{"nmae": "Ada"}`, http.StatusBadRequest, ""},
		{"invalid date", `{"name": "Ada", "experiences": [{"company": "X", "role": "Dev", "startDate": "2022"}]}`,
			http.StatusUnprocessableEntity, "experiences[0].startDate"},
		{"business rules broken", `{"name": "", "experiences": []}`,
			http.StatusUnprocessableEntity, "name is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, newTestRouter(), http.MethodPut, "/api/resume", tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			got := decode[errorBody](t, rec)
			if got.Error == "" {
				t.Error(`response has no "error" message`)
			}
			if tt.wantDetail != "" && !containsSubstring(got.Details, tt.wantDetail) {
				t.Errorf("details = %q, want one containing %q", got.Details, tt.wantDetail)
			}
		})
	}
}

func TestPutResume_ListsEveryViolation(t *testing.T) {
	rec := do(t, newTestRouter(), http.MethodPut, "/api/resume",
		`{"name": "", "experiences": [{"company": "", "role": "Dev", "startDate": "2022-01"}]}`)

	got := decode[errorBody](t, rec)
	if len(got.Details) != 2 {
		t.Errorf("details = %q, want 2 entries (name and company)", got.Details)
	}
}

func TestPutResume_RejectsHugeBody(t *testing.T) {
	huge := `{"name": "` + strings.Repeat("a", 2<<20) + `"}` // ~2 MiB

	rec := do(t, newTestRouter(), http.MethodPut, "/api/resume", huge)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
}

func TestGetResume_NotFoundBeforeFirstSave(t *testing.T) {
	rec := do(t, newTestRouter(), http.MethodGet, "/api/resume", "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestGetResume_ReturnsLatestVersion(t *testing.T) {
	h := newTestRouter()
	do(t, h, http.MethodPut, "/api/resume", validResumeBody)
	do(t, h, http.MethodPut, "/api/resume", strings.Replace(validResumeBody, "Ada Lovelace", "Ada King", 1))

	rec := do(t, h, http.MethodGet, "/api/resume", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	got := decode[versionBody](t, rec)
	if got.Version != 2 || !strings.Contains(string(got.Resume), "Ada King") {
		t.Errorf("got version %d %s, want version 2 with Ada King", got.Version, got.Resume)
	}
}

func containsSubstring(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestGetResumeVersion(t *testing.T) {
	h := newTestRouter()
	do(t, h, http.MethodPut, "/api/resume", validResumeBody)
	do(t, h, http.MethodPut, "/api/resume", validResumeBody)

	rec := do(t, h, http.MethodGet, "/api/resume/versions/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	if got := decode[versionBody](t, rec); got.Version != 1 || len(got.Resume) == 0 {
		t.Errorf("body = %+v, want version 1 with its resume", got)
	}

	// Anything that is not an existing version is simply "not found";
	// malformed numbers never reach the database.
	for _, n := range []string{"3", "0", "-1", "+1", "01", "abc", "1.5", "99999999999999999999"} {
		rec := do(t, h, http.MethodGet, "/api/resume/versions/"+n, "")
		if rec.Code != http.StatusNotFound || decode[errorBody](t, rec).Error != "resume version not found" {
			t.Errorf("version %q: status = %d, body %s; want 404 \"resume version not found\"", n, rec.Code, rec.Body)
		}
	}
}

func TestPostAdditions(t *testing.T) {
	const path = "/api/resume/additions"
	const highlight = `{"highlights":[{"text":"Used Claude Code","experience":{"company":"Analytical Engines","role":"Backend Developer","startDate":"%s"}}]}`
	h := newTestRouter()
	if rec := do(t, h, http.MethodPost, path, `{"skills":["Claude Code"]}`); rec.Code != http.StatusNotFound {
		t.Errorf("no resume yet: got %d, want 404", rec.Code)
	}
	do(t, h, http.MethodPut, "/api/resume", validResumeBody)

	rec := do(t, h, http.MethodPost, path, strings.Replace(highlight, "%s", "2022-01", 1))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	got := decode[versionBody](t, rec)
	if got.Version != 2 || !strings.Contains(string(got.Resume), `["Built the API","Used Claude Code"]`) {
		t.Errorf("got version %d %s", got.Version, got.Resume)
	}

	for body, want := range map[string]int{
		`{"skill":["x"]}`: http.StatusBadRequest,
		`{}`:              http.StatusUnprocessableEntity,
		strings.Replace(highlight, "%s", "2021-01", 1): http.StatusUnprocessableEntity, // another experience
		strings.Replace(highlight, "%s", "soon", 1):    http.StatusUnprocessableEntity,
	} {
		if rec := do(t, h, http.MethodPost, path, body); rec.Code != want {
			t.Errorf("%s: got %d, want %d", body, rec.Code, want)
		}
	}
}
