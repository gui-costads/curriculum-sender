package http

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeAsker struct {
	out   tailoring.Questions
	err   error
	input application.QuestionInput
}

func (f *fakeAsker) AskBeforeTailoring(_ context.Context, in application.QuestionInput) (tailoring.Questions, error) {
	f.input = in
	return f.out, f.err
}

func newQuestionRouter(f *fakeAsker) http.Handler {
	s := testServices()
	s.Questions = f
	return NewRouter(s, testConfig)
}

func TestQuestions(t *testing.T) {
	f := &fakeAsker{out: tailoring.Questions{
		List:  []tailoring.Question{{Text: "What should stand out?", Reason: "APIs"}},
		Usage: usage.Usage{Model: "m", InputTokens: 1, OutputTokens: 2, CostMicroUSD: 3, CostKnown: true},
	}}
	rec := do(t, newQuestionRouter(f), http.MethodPost, "/api/jobs/questions", `{"url":"https://x.example/1","description":"pasted"}`)

	want := `{"questions":[{"question":"What should stand out?","reason":"APIs"}],"usage":{"model":"m","inputTokens":1,"outputTokens":2,"costMicroUsd":3}}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if f.input != (application.QuestionInput{URL: "https://x.example/1", Description: "pasted"}) {
		t.Errorf("use case got %+v", f.input)
	}
}

func TestQuestions_NoneIsAnEmptyList(t *testing.T) {
	rec := do(t, newQuestionRouter(&fakeAsker{}), http.MethodPost, "/api/jobs/questions", `{"url":"https://x.example/1"}`)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"questions":[]}` {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
}

func TestQuestions_Errors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{job.ErrUnreadable, http.StatusUnprocessableEntity, "job_unreadable"},
		{tailoring.ErrQuestionsFailed, http.StatusBadGateway, "questions_failed"},
		{upstream.ErrNoCredit, http.StatusServiceUnavailable, "llm_no_credit"},
	}
	for _, tt := range tests {
		rec := do(t, newQuestionRouter(&fakeAsker{err: tt.err}), http.MethodPost, "/api/jobs/questions", `{"url":"https://x.example/1"}`)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), `"code":"`+tt.code+`"`) {
			t.Errorf("%v: got %d %s", tt.err, rec.Code, rec.Body)
		}
	}
	if rec := do(t, newQuestionRouter(&fakeAsker{}), http.MethodPost, "/api/jobs/questions", `{"link":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: got %d, want 400", rec.Code)
	}
}

func TestPostJob_Guidance(t *testing.T) {
	p := samplePosting(t)
	tailorer := &fakeTailorer{out: application.TailorOutput{Posting: p, Tailored: sampleTailored(t, p)}}
	h := newJobsRouter(tailorer, &fakeJobReader{})

	rec := do(t, h, http.MethodPost, "/api/jobs", `{"url":"https://x.example/1","guidance":[{"question":"Focus?","answer":"APIs"}]}`)
	if want := []tailoring.Guidance{{Question: "Focus?", Answer: "APIs"}}; rec.Code != http.StatusCreated || !reflect.DeepEqual(tailorer.input.Guidance, want) {
		t.Errorf("got %d, guidance %+v", rec.Code, tailorer.input.Guidance)
	}

	tailorer.err = tailoring.ValidateGuidance([]tailoring.Guidance{{}})
	rec = do(t, h, http.MethodPost, "/api/jobs", `{"url":"https://x.example/1","guidance":[{"question":"","answer":""}]}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "guidance is invalid") {
		t.Errorf("got %d %s, want 422", rec.Code, rec.Body)
	}
}
