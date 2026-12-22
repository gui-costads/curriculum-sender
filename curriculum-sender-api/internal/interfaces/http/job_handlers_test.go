package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// --- fakes of the use cases (the handlers depend on small interfaces) ---

type fakeTailorer struct {
	out    application.TailorOutput
	err    error
	input  application.TailorInput
	called bool
}

func (f *fakeTailorer) TailorResumeForJob(_ context.Context, in application.TailorInput) (application.TailorOutput, error) {
	f.input, f.called = in, true
	return f.out, f.err
}

type fakeJobReader struct {
	list   []job.Posting
	detail application.JobPostingDetail
	err    error
	gotID  string
}

func (f *fakeJobReader) ListJobPostings(context.Context) ([]job.Posting, error) { return f.list, f.err }

func (f *fakeJobReader) GetJobPosting(_ context.Context, id string) (application.JobPostingDetail, error) {
	f.gotID = id
	return f.detail, f.err
}

func newJobsRouter(tailorer *fakeTailorer, reader *fakeJobReader) http.Handler {
	s := testServices()
	s.Tailor, s.Jobs = tailorer, reader
	return NewRouter(s, testConfig)
}

// --- fixtures ---

func samplePosting(t *testing.T) job.Posting {
	t.Helper()
	u, err := job.ParseURL("https://jobs.example.com/42")
	if err != nil {
		t.Fatal(err)
	}
	return job.NewPosting(u, "Go Developer", "Example", testNow)
}

func sampleTailored(t *testing.T, p job.Posting) tailoring.TailoredResume {
	t.Helper()
	start, _ := resume.ParseYearMonth("2022-01")
	content := tailoring.Content{
		Name: "Ada",
		Experiences: []tailoring.Experience{{
			Company: "Acme", Role: "Developer", Period: resume.Period{Start: start},
			Highlights: []tailoring.Highlight{{Text: "Built a billing API in Go", Source: 0}},
		}},
	}
	tr, err := tailoring.RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", string(p.ID()), 2, "Hiring a Go developer.", content, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// Response shapes, decoded as the frontend will read them.
type postingBody struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Company   string    `json:"company"`
	CreatedAt time.Time `json:"createdAt"`
}

type tailoredBody struct {
	ID             string    `json:"id"`
	ResumeVersion  int       `json:"resumeVersion"`
	JobDescription string    `json:"jobDescription"`
	CreatedAt      time.Time `json:"createdAt"`
	Resume         struct {
		Name        string `json:"name"`
		Experiences []struct {
			Highlights []struct {
				Text   string `json:"text"`
				Source int    `json:"source"`
			} `json:"highlights"`
		} `json:"experiences"`
	} `json:"resume"`
}

// --- POST /api/jobs ---

func TestPostJob_CreatesTailoredResume(t *testing.T) {
	p := samplePosting(t)
	tailorer := &fakeTailorer{out: application.TailorOutput{Posting: p, Tailored: sampleTailored(t, p)}}
	h := newJobsRouter(tailorer, &fakeJobReader{})

	rec := do(t, h, http.MethodPost, "/api/jobs", `{"url": "https://jobs.example.com/42", "description": "pasted text"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/jobs/"+string(p.ID()) {
		t.Errorf("Location = %q", loc)
	}
	if !reflect.DeepEqual(tailorer.input, application.TailorInput{URL: "https://jobs.example.com/42", Description: "pasted text"}) {
		t.Errorf("use case got %+v", tailorer.input)
	}

	got := decode[struct {
		JobPosting     postingBody  `json:"jobPosting"`
		TailoredResume tailoredBody `json:"tailoredResume"`
	}](t, rec)
	if got.JobPosting.ID != string(p.ID()) || got.JobPosting.URL != "https://jobs.example.com/42" ||
		got.JobPosting.Title != "Go Developer" || got.JobPosting.Company != "Example" || !got.JobPosting.CreatedAt.Equal(testNow) {
		t.Errorf("jobPosting = %+v", got.JobPosting)
	}
	tr := got.TailoredResume
	if tr.ResumeVersion != 2 || tr.JobDescription != "Hiring a Go developer." || tr.Resume.Name != "Ada" ||
		tr.Resume.Experiences[0].Highlights[0].Text != "Built a billing API in Go" {
		t.Errorf("tailoredResume = %+v", tr)
	}
}

func TestPostJob_BadRequestBody(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":      `{`,
		"unknown field": `{"url": "https://x.com", "link": "y"}`,
		"wrong type":    `{"url": 42}`,
	} {
		t.Run(name, func(t *testing.T) {
			tailorer := &fakeTailorer{}
			rec := do(t, newJobsRouter(tailorer, &fakeJobReader{}), http.MethodPost, "/api/jobs", body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
			if !reflect.DeepEqual(tailorer.input, application.TailorInput{}) {
				t.Errorf("use case was called with a bad body")
			}
		})
	}
}

func TestPostJob_ErrorStatuses(t *testing.T) {
	fabrication := errors.Join(
		fmt.Errorf("skills[1]: %w", tailoring.ErrSkillNotInResume),
		fmt.Errorf("experiences[0].highlights[0]: %w", tailoring.ErrNumberNotInSource),
	)
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantError   string // part of the summary
		wantDetails int
		wantCode    string // stable, for the front to branch on; "" = no code
	}{
		{"unreadable job", fmt.Errorf("%w: status 403", job.ErrUnreadable), http.StatusUnprocessableEntity, "description", 1, "job_unreadable"},
		{"invalid URL", job.ErrInvalidURL, http.StatusUnprocessableEntity, "job", 1, "job_invalid"},
		{"no resume yet", fmt.Errorf("loading the active resume: %w", resume.ErrNotFound), http.StatusNotFound, "resume", 0, "resume_not_found"},
		{"fabrication after the new attempt", fabrication, http.StatusUnprocessableEntity, "not in your resume", 2, "fabrication"},
		{"tailor failed", fmt.Errorf("%w: answer cut off", tailoring.ErrTailorFailed), http.StatusBadGateway, "generate", 1, "tailor_failed"},
		{"unexpected", errors.New("connection refused"), http.StatusInternalServerError, "internal", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newJobsRouter(&fakeTailorer{err: tt.err}, &fakeJobReader{})
			rec := do(t, h, http.MethodPost, "/api/jobs", `{"url": "https://jobs.example.com/42"}`)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			got := decode[errorBody](t, rec)
			if !strings.Contains(got.Error, tt.wantError) || len(got.Details) != tt.wantDetails || got.Code != tt.wantCode {
				t.Errorf("body = %+v, want error mentioning %q, %d details and code %q", got, tt.wantError, tt.wantDetails, tt.wantCode)
			}
			if strings.Contains(rec.Body.String(), "connection refused") {
				t.Errorf("internal error leaked to the client: %s", rec.Body)
			}
		})
	}
}

// --- GET /api/jobs and /api/jobs/{id} ---

func TestListJobs(t *testing.T) {
	p := samplePosting(t)
	rec := do(t, newJobsRouter(&fakeTailorer{}, &fakeJobReader{list: []job.Posting{p}}), http.MethodGet, "/api/jobs", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		JobPostings []postingBody `json:"jobPostings"`
	}](t, rec)
	if len(got.JobPostings) != 1 || got.JobPostings[0].ID != string(p.ID()) {
		t.Errorf("jobPostings = %+v", got.JobPostings)
	}
}

func TestListJobs_EmptyIsAnEmptyList(t *testing.T) {
	rec := do(t, newJobsRouter(&fakeTailorer{}, &fakeJobReader{}), http.MethodGet, "/api/jobs", "")
	if body := strings.TrimSpace(rec.Body.String()); body != `{"jobPostings":[]}` {
		t.Errorf("body = %s, want an empty list (not null)", body)
	}
}

func TestGetJob(t *testing.T) {
	p := samplePosting(t)
	reader := &fakeJobReader{detail: application.JobPostingDetail{Posting: p, Tailored: []tailoring.TailoredResume{sampleTailored(t, p)}}}

	rec := do(t, newJobsRouter(&fakeTailorer{}, reader), http.MethodGet, "/api/jobs/"+string(p.ID()), "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	if reader.gotID != string(p.ID()) {
		t.Errorf("use case got id %q", reader.gotID)
	}
	got := decode[struct {
		JobPosting      postingBody    `json:"jobPosting"`
		TailoredResumes []tailoredBody `json:"tailoredResumes"`
	}](t, rec)
	if got.JobPosting.ID != string(p.ID()) || len(got.TailoredResumes) != 1 || got.TailoredResumes[0].Resume.Name != "Ada" {
		t.Errorf("body = %+v", got)
	}
}

// Each tailored resume of the detail carries its coverage; empty lists are
// [] (never null), so the front can read them without checking.
func TestGetJob_Coverage(t *testing.T) {
	p := samplePosting(t)
	tr := sampleTailored(t, p)
	reader := &fakeJobReader{detail: application.JobPostingDetail{
		Posting:  p,
		Tailored: []tailoring.TailoredResume{tr},
		Coverage: map[tailoring.ID]tailoring.Coverage{tr.ID(): {Used: []string{"Go"}, Missing: []string{"AWS"}}},
	}}

	rec := do(t, newJobsRouter(&fakeTailorer{}, reader), http.MethodGet, "/api/jobs/"+string(p.ID()), "")

	want := `"coverage":{"used":["Go"],"unused":[],"missing":["AWS"],"unsure":[]}`
	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

// The usage goes out as recorded; a cost the adapter could not price is
// null, and a tailored resume saved before usage was recorded has none.
func TestGetJob_Usage(t *testing.T) {
	p := samplePosting(t)
	known := sampleTailored(t, p).WithUsage(usage.Usage{Model: "claude-haiku-5-5", InputTokens: 9000, OutputTokens: 3000, CostMicroUSD: 2400, CostKnown: true})
	unknown := sampleTailored(t, p).WithUsage(usage.Usage{Model: "claude-future-9", InputTokens: 100, OutputTokens: 10})
	none := sampleTailored(t, p)
	reader := &fakeJobReader{detail: application.JobPostingDetail{Posting: p, Tailored: []tailoring.TailoredResume{known, unknown, none}}}

	rec := do(t, newJobsRouter(&fakeTailorer{}, reader), http.MethodGet, "/api/jobs/"+string(p.ID()), "")

	body := rec.Body.String()
	for _, want := range []string{
		`"usage":{"model":"claude-haiku-5-5","inputTokens":9000,"outputTokens":3000,"costMicroUsd":2400}`,
		`"usage":{"model":"claude-future-9","inputTokens":100,"outputTokens":10,"costMicroUsd":null}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %s\nwant it to contain %s", body, want)
		}
	}
	if n := strings.Count(body, `"usage"`); n != 2 {
		t.Errorf("usage appears %d times, want 2 (none for the old record)", n)
	}
}

func TestGetJob_NotFound(t *testing.T) {
	rec := do(t, newJobsRouter(&fakeTailorer{}, &fakeJobReader{err: job.ErrNotFound}), http.MethodGet, "/api/jobs/whatever", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404; body %s", rec.Code, rec.Body)
	}
}

func sampleOutput(t *testing.T) application.TailorOutput {
	p := samplePosting(t)
	return application.TailorOutput{Posting: p, Tailored: sampleTailored(t, p)}
}
