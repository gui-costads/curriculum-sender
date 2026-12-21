package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeLetterWriter struct {
	letter                tailoring.CoverLetter
	err                   error
	gotPosting, gotTailor string
}

func (f *fakeLetterWriter) WriteCoverLetter(_ context.Context, postingID, tailoredID string) (tailoring.CoverLetter, error) {
	f.gotPosting, f.gotTailor = postingID, tailoredID
	return f.letter, f.err
}

const (
	letterPostingID  = "6f1c3e1a-0000-4000-8000-0000000000d1"
	letterTailoredID = "6f1c3e1a-0000-4000-8000-0000000000d2"
	letterPath       = "/api/jobs/" + letterPostingID + "/tailored-resumes/" + letterTailoredID + "/cover-letters"
)

func sampleLetter(t *testing.T) tailoring.CoverLetter {
	t.Helper()
	c, err := tailoring.RestoreCoverLetter("6f1c3e1a-0000-4000-8000-0000000000d3", letterTailoredID,
		[]tailoring.Paragraph{
			{Text: "Hello, Example team.", Sources: []tailoring.HighlightRef{}},
			{Text: "I built the billing API.", Sources: []tailoring.HighlightRef{{Experience: 0, Highlight: 1}}},
		},
		time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC),
		usage.Usage{Model: "claude-haiku-5-5", InputTokens: 3000, OutputTokens: 600, CostMicroUSD: 600, CostKnown: true})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const sampleLetterJSON = `{"id":"6f1c3e1a-0000-4000-8000-0000000000d3","createdAt":"2026-12-21T18:00:00Z",` +
	`"paragraphs":[{"text":"Hello, Example team.","sources":[]},{"text":"I built the billing API.","sources":[{"experience":0,"highlight":1}]}],` +
	`"usage":{"model":"claude-haiku-5-5","inputTokens":3000,"outputTokens":600,"costMicroUsd":600}}`

func newLetterRouter(f *fakeLetterWriter) http.Handler {
	s := testServices()
	s.Letters = f
	return NewRouter(s, testConfig)
}

func TestWriteCoverLetter_Created(t *testing.T) {
	f := &fakeLetterWriter{letter: sampleLetter(t)}
	rec := do(t, newLetterRouter(f), http.MethodPost, letterPath, `{}`)

	if rec.Code != http.StatusCreated || strings.TrimSpace(rec.Body.String()) != `{"coverLetter":`+sampleLetterJSON+`}` {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if f.gotPosting != letterPostingID || f.gotTailor != letterTailoredID {
		t.Errorf("use case got %q, %q", f.gotPosting, f.gotTailor)
	}
}

// No body is needed, but it must be JSON: forms and text/plain cross sites
// without a preflight (the second lock against CSRF, as on every write).
func TestWriteCoverLetter_NeedsJSON(t *testing.T) {
	f := &fakeLetterWriter{letter: sampleLetter(t)}
	req := httptest.NewRequest(http.MethodPost, letterPath, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	newLetterRouter(f).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType || f.gotPosting != "" {
		t.Errorf("got %d (use case called: %v), want 415", rec.Code, f.gotPosting != "")
	}
}

func TestWriteCoverLetter_Errors(t *testing.T) {
	tests := []struct {
		err      error
		status   int
		wantCode string
	}{
		{job.ErrNotFound, http.StatusNotFound, ""},
		{tailoring.ErrNotFound, http.StatusNotFound, ""},
		{tailoring.ErrLetterFailed, http.StatusBadGateway, `"code":"letter_failed"`},
		{tailoring.ErrNumberNotInSource, http.StatusUnprocessableEntity, `"code":"fabrication"`},
		{upstream.ErrNoCredit, http.StatusServiceUnavailable, `"code":"llm_no_credit"`},
	}
	for _, tt := range tests {
		rec := do(t, newLetterRouter(&fakeLetterWriter{err: tt.err}), http.MethodPost, letterPath, `{}`)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.wantCode) {
			t.Errorf("%v: got %d %s, want %d %s", tt.err, rec.Code, rec.Body, tt.status, tt.wantCode)
		}
	}
}

func TestGetJobPosting_WithCoverLetter(t *testing.T) {
	u, err := job.ParseURL("https://jobs.example.com/1")
	if err != nil {
		t.Fatal(err)
	}
	p := job.NewPosting(u, "Go Developer", "Example", testNow)
	tr, err := tailoring.RestoreTailoredResume(letterTailoredID, string(p.ID()), 1, "We use Go.", tailoring.Content{Name: "Ada"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	reader := &fakeJobReader{detail: application.JobPostingDetail{
		Posting: p, Tailored: []tailoring.TailoredResume{tr},
		Letters: map[tailoring.ID]tailoring.CoverLetter{tr.ID(): sampleLetter(t)},
	}}
	rec := do(t, newJobsRouter(&fakeTailorer{}, reader), http.MethodGet, "/api/jobs/"+string(p.ID()), "")

	if !strings.Contains(rec.Body.String(), `"coverLetter":`+sampleLetterJSON) {
		t.Errorf("detail lacks the cover letter: %s", rec.Body)
	}
}
