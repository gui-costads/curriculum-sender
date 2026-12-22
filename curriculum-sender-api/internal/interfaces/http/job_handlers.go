package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// JobTailorer and JobReader are the use cases the job handlers need,
// declared here, by the consumer. application.TailoringService and
// application.JobService satisfy them without saying so (Go interfaces are
// implicit), and tests use small fakes instead of the whole use case.
type JobTailorer interface {
	TailorResumeForJob(ctx context.Context, in application.TailorInput) (application.TailorOutput, error)
}

type JobReader interface {
	ListJobPostings(ctx context.Context) ([]job.Posting, error)
	GetJobPosting(ctx context.Context, id string) (application.JobPostingDetail, error)
}

type jobHandlers struct {
	tailor JobTailorer
	reader JobReader
}

// postJobRequest is the body of POST /api/jobs. Description is the job text
// pasted by the Owner, needed when the link cannot be read.
type postJobRequest struct {
	URL         string `json:"url"`
	Description string `json:"description"`
	// Guidance: the Owner's answers to POST /api/jobs/questions, optional.
	Guidance []struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	} `json:"guidance"`
}

type postingResponse struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Company   string    `json:"company"`
	CreatedAt time.Time `json:"createdAt"`
}

type tailoredResponse struct {
	ID             string          `json:"id"`
	ResumeVersion  int             `json:"resumeVersion"`
	JobDescription string          `json:"jobDescription"`
	CreatedAt      time.Time       `json:"createdAt"`
	Resume         json.RawMessage `json:"resume"` // already encoded by resumejson
	// Only in GET /api/jobs/{id}: after a POST the front opens the detail.
	Coverage *coverageResponse `json:"coverage,omitempty"`
	// Absent for tailored resumes saved before usage was recorded.
	Usage *usageResponse `json:"usage,omitempty"`
	// Only in GET /api/jobs/{id}: the latest cover letter, when there is one.
	CoverLetter *letterResponse `json:"coverLetter,omitempty"`
}

// usageResponse: tokens and the estimated cost in millionths of a dollar
// (an integer, as stored; the front formats it). null cost = the model's
// price was unknown.
type usageResponse struct {
	Model        string `json:"model"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	CostMicroUSD *int64 `json:"costMicroUsd"`
}

// coverageResponse is tailoring.Coverage with lists that are never null.
type coverageResponse struct {
	Used    []string `json:"used"`
	Unused  []string `json:"unused"`
	Missing []string `json:"missing"`
	Unsure  []string `json:"unsure"`
}

func toCoverageResponse(c tailoring.Coverage) *coverageResponse {
	list := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	return &coverageResponse{Used: list(c.Used), Unused: list(c.Unused), Missing: list(c.Missing), Unsure: list(c.Unsure)}
}

// post generates a TailoredResume for a job. It is synchronous: the request
// waits for Claude (it can take a minute). If the client gives up, the
// request's context is cancelled and so is the call to Claude.
func (h jobHandlers) post(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req postJobRequest
	if err := decodeStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, `request body must be {"url": "...", "description": "optional pasted job text", "guidance": [{"question": "...", "answer": "..."}]}`, []string{err.Error()})
		return
	}

	in := application.TailorInput{URL: req.URL, Description: req.Description}
	for _, g := range req.Guidance {
		in.Guidance = append(in.Guidance, tailoring.Guidance(g))
	}
	out, err := h.tailor.TailorResumeForJob(r.Context(), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	tailored, err := toTailoredResponse(out.Tailored)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.Header().Set("Location", "/api/jobs/"+string(out.Posting.ID()))
	writeJSON(w, http.StatusCreated, struct {
		JobPosting     postingResponse  `json:"jobPosting"`
		TailoredResume tailoredResponse `json:"tailoredResume"`
	}{toPostingResponse(out.Posting), tailored})
}

func (h jobHandlers) list(w http.ResponseWriter, r *http.Request) {
	postings, err := h.reader.ListJobPostings(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	resp := make([]postingResponse, 0, len(postings)) // [] and never null in JSON
	for _, p := range postings {
		resp = append(resp, toPostingResponse(p))
	}
	writeJSON(w, http.StatusOK, struct {
		JobPostings []postingResponse `json:"jobPostings"`
	}{resp})
}

func (h jobHandlers) get(w http.ResponseWriter, r *http.Request) {
	// r.PathValue reads the {id} wildcard of the route pattern (Go 1.22+).
	detail, err := h.reader.GetJobPosting(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	tailored := make([]tailoredResponse, 0, len(detail.Tailored))
	for _, t := range detail.Tailored {
		tr, err := toTailoredResponse(t)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if c, ok := detail.Coverage[t.ID()]; ok {
			tr.Coverage = toCoverageResponse(c)
		}
		if c, ok := detail.Letters[t.ID()]; ok {
			tr.CoverLetter = toLetterResponse(c)
		}
		tailored = append(tailored, tr)
	}
	writeJSON(w, http.StatusOK, struct {
		JobPosting      postingResponse    `json:"jobPosting"`
		TailoredResumes []tailoredResponse `json:"tailoredResumes"`
	}{toPostingResponse(detail.Posting), tailored})
}

func toPostingResponse(p job.Posting) postingResponse {
	return postingResponse{
		ID:        string(p.ID()),
		URL:       p.URL().String(),
		Title:     p.Title(),
		Company:   p.Company(),
		CreatedAt: p.CreatedAt(),
	}
}

func toTailoredResponse(t tailoring.TailoredResume) (tailoredResponse, error) {
	doc, err := resumejson.MarshalTailored(t.Content())
	if err != nil {
		return tailoredResponse{}, err
	}
	return tailoredResponse{
		ID:             string(t.ID()),
		ResumeVersion:  t.ResumeVersion(),
		JobDescription: t.JobDescription().String(),
		CreatedAt:      t.CreatedAt(),
		Resume:         doc,
		Usage:          toUsageResponse(t),
	}, nil
}

func toUsageResponse(t tailoring.TailoredResume) *usageResponse {
	u, ok := t.Usage()
	if !ok {
		return nil
	}
	return newUsageResponse(u)
}

// newUsageResponse is the single usage → JSON mapping (tailored resumes and
// imports); nil for no usage, so the field is left out.
func newUsageResponse(u usage.Usage) *usageResponse {
	if u == (usage.Usage{}) {
		return nil
	}
	r := &usageResponse{Model: u.Model, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	if u.CostKnown {
		r.CostMicroUSD = &u.CostMicroUSD
	}
	return r
}
