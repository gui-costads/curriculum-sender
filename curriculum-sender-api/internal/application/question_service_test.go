package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
)

type fakeQuestioner struct {
	out      tailoring.Questions
	err      error
	requests []tailoring.QuestionRequest
}

func (f *fakeQuestioner) AskQuestions(_ context.Context, req tailoring.QuestionRequest) (tailoring.Questions, error) {
	f.requests = append(f.requests, req)
	return f.out, f.err
}

type fakeQuestionUsages struct {
	saved []usage.Usage
	err   error
}

func (f *fakeQuestionUsages) SaveQuestions(_ context.Context, u usage.Usage, _ time.Time) error {
	f.saved = append(f.saved, u)
	return f.err
}

func newQuestionService(t *testing.T, withResume bool) (*QuestionService, *fakeQuestioner, *fakeFetcher, *fakeQuestionUsages) {
	t.Helper()
	resumes := memory.NewResumeRepository()
	if withResume {
		v, err := resume.FirstVersion(baseResume(), fixedNow)
		if err != nil {
			t.Fatal(err)
		}
		if err := resumes.Save(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	q := &fakeQuestioner{out: tailoring.Questions{
		List:  []tailoring.Question{{Text: " What should stand out? ", Reason: "The job asks for APIs."}, {Text: " "}},
		Usage: usage.Usage{Model: "claude-haiku-5-5", InputTokens: 2000, OutputTokens: 300, CostMicroUSD: 350, CostKnown: true},
	}}
	fetcher := &fakeFetcher{text: "Fetched job: Go developer wanted."}
	usages := &fakeQuestionUsages{}
	return NewQuestionService(resumes, fetcher, q, usages, func() time.Time { return fixedNow }), q, fetcher, usages
}

func TestAskBeforeTailoring(t *testing.T) {
	svc, q, fetcher, usages := newQuestionService(t, true)

	got, err := svc.AskBeforeTailoring(context.Background(), QuestionInput{URL: jobURL})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.List) != 1 || got.List[0].Text != "What should stand out?" {
		t.Errorf("questions = %+v, want only the usable one", got.List)
	}
	if req := q.requests[0]; req.Resume.Name != "Ada" || req.Job.String() != "Fetched job: Go developer wanted." {
		t.Errorf("request = %+v", req)
	}
	if fetcher.calls != 1 || len(usages.saved) != 1 || usages.saved[0].CostMicroUSD != 350 {
		t.Errorf("fetched %d times, saved usage %+v", fetcher.calls, usages.saved)
	}
}

func TestAskBeforeTailoring_PastedTextIsNotFetched(t *testing.T) {
	svc, q, fetcher, _ := newQuestionService(t, true)

	if _, err := svc.AskBeforeTailoring(context.Background(), QuestionInput{URL: jobURL, Description: "Pasted job"}); err != nil {
		t.Fatal(err)
	}
	if fetcher.calls != 0 || q.requests[0].Job.String() != "Pasted job" {
		t.Errorf("fetched %d times, job = %q", fetcher.calls, q.requests[0].Job)
	}
}

func TestAskBeforeTailoring_FailsBeforePaying(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		withResume bool
		fetchErr   error
		want       error
	}{
		{"invalid URL", "ftp://x", true, nil, job.ErrInvalid},
		{"no resume", jobURL, false, nil, resume.ErrNotFound},
		{"unreadable", jobURL, true, job.ErrUnreadable, job.ErrUnreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, q, fetcher, _ := newQuestionService(t, tt.withResume)
			fetcher.err = tt.fetchErr
			_, err := svc.AskBeforeTailoring(context.Background(), QuestionInput{URL: tt.url})
			if !errors.Is(err, tt.want) || len(q.requests) != 0 {
				t.Errorf("err = %v with %d calls, want %v and no call", err, len(q.requests), tt.want)
			}
		})
	}
}

// The questions were paid for and are useful: failing to record the cost
// only goes to the log.
func TestAskBeforeTailoring_UsageNotSavedStillAsks(t *testing.T) {
	svc, _, _, usages := newQuestionService(t, true)
	usages.err = errors.New("db down")

	if got, err := svc.AskBeforeTailoring(context.Background(), QuestionInput{URL: jobURL}); err != nil || len(got.List) != 1 {
		t.Errorf("got %+v, %v; want the question", got, err)
	}
}
