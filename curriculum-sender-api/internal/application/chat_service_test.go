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

type fakeExplainer struct {
	answer   tailoring.Answer
	err      error
	requests []tailoring.ExplainRequest
}

func (f *fakeExplainer) Explain(_ context.Context, req tailoring.ExplainRequest) (tailoring.Answer, error) {
	f.requests = append(f.requests, req)
	return f.answer, f.err
}

type fakeChatUsages struct {
	saved []usage.Usage
	err   error
}

func (f *fakeChatUsages) SaveChat(_ context.Context, u usage.Usage, _ time.Time) error {
	f.saved = append(f.saved, u)
	return f.err
}

type chatSetup struct {
	svc       *ChatService
	explainer *fakeExplainer
	usages    *fakeChatUsages
	letters   *fakeLetters
	posting   job.Posting
}

func newChatSetup(t *testing.T) chatSetup {
	t.Helper()
	ctx := context.Background()
	resumes := memory.NewResumeRepository()
	v, err := resume.FirstVersion(baseResume(), letterNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := resumes.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	u, err := job.ParseURL(jobURL)
	if err != nil {
		t.Fatal(err)
	}
	posting := job.NewPosting(u, "Go Developer", "Example Inc", letterNow)
	tr, err := tailoring.RestoreTailoredResume(tailoredID, string(posting.ID()), v.Number(), "Hiring a Go developer.", honest().Content, letterNow)
	if err != nil {
		t.Fatal(err)
	}
	tr = tr.WithGuidance([]tailoring.Guidance{{Question: "Focus?", Answer: "APIs"}})
	explainer := &fakeExplainer{answer: tailoring.Answer{
		Text:  "O highlight foi reescrito a partir do original 0.",
		Usage: usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 200, CostMicroUSD: 500, CostKnown: true},
	}}
	usages := &fakeChatUsages{}
	letters := &fakeLetters{}
	svc := NewChatService(
		&fakeJobs{byURL: map[string]job.Posting{u.String(): posting}},
		&fakeTailored{saved: []tailoring.TailoredResume{tr}},
		resumes, letters, explainer, usages, func() time.Time { return letterNow },
	)
	return chatSetup{svc: svc, explainer: explainer, usages: usages, letters: letters, posting: posting}
}

var question = []tailoring.ChatMessage{{Role: tailoring.RoleOwner, Text: "Por que o highlight mudou?"}}

func TestAsk_AnswersFromTheTailoredResumeAndItsSources(t *testing.T) {
	s := newChatSetup(t)

	got, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, question)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if got.Text != s.explainer.answer.Text {
		t.Errorf("answer = %q", got.Text)
	}
	req := s.explainer.requests[0]
	if req.Resume.Name != "Ada" || req.Tailored.Headline != "Go Developer" || req.Job.String() != "Hiring a Go developer." ||
		req.JobTitle != "Go Developer" || req.Company != "Example Inc" || req.Letter != nil || len(req.Messages) != 1 ||
		len(req.Guidance) != 1 || req.Guidance[0].Answer != "APIs" {
		t.Errorf("request = %+v", req)
	}
	// Paid for: it counts in the month's spend.
	if len(s.usages.saved) != 1 || s.usages.saved[0].CostMicroUSD != 500 {
		t.Errorf("saved usage = %+v", s.usages.saved)
	}
}

func TestAsk_ReviewsWhatClaudeProposes(t *testing.T) {
	s := newChatSetup(t)
	s.explainer.answer.Proposal = tailoring.Proposal{Skills: []string{"Claude Code", "Kubernetes"}}
	msgs := []tailoring.ChatMessage{{Role: tailoring.RoleOwner, Text: "Uso o Claude Code para programar."}}

	got, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, msgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Suggestions) != 2 || got.Suggestions[0].Unstated != nil || len(got.Suggestions[1].Unstated) != 1 {
		t.Errorf("suggestions = %+v; want only Kubernetes marked as not stated", got.Suggestions)
	}
}

func TestAsk_SendsTheLatestCoverLetter(t *testing.T) {
	s := newChatSetup(t)
	letter, err := tailoring.RestoreCoverLetter("6f1c3e1a-0000-4000-8000-0000000000e1", tailoredID,
		[]tailoring.Paragraph{{Text: "Olá, equipe."}}, letterNow, usage.Usage{})
	if err != nil {
		t.Fatal(err)
	}
	s.letters.saved = []tailoring.CoverLetter{letter}

	if _, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, question); err != nil {
		t.Fatal(err)
	}
	if l := s.explainer.requests[0].Letter; len(l) != 1 || l[0].Text != "Olá, equipe." {
		t.Errorf("letter = %+v", l)
	}
}

func TestAsk_InvalidChatCostsNothing(t *testing.T) {
	s := newChatSetup(t)

	_, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, nil)
	if !errors.Is(err, tailoring.ErrInvalidChat) || len(s.explainer.requests) != 0 {
		t.Errorf("err = %v, %d calls; want ErrInvalidChat and no call", err, len(s.explainer.requests))
	}
}

func TestAsk_UnknownTailoredResume(t *testing.T) {
	s := newChatSetup(t)

	_, err := s.svc.Ask(context.Background(), string(s.posting.ID()), "6f1c3e1a-0000-4000-8000-0000000000fe", question)
	if !errors.Is(err, tailoring.ErrNotFound) || len(s.explainer.requests) != 0 {
		t.Errorf("err = %v; want ErrNotFound and no call", err)
	}
}

// The answer was paid for and is useful: failing to record its cost only
// goes to the log.
func TestAsk_UsageNotSavedStillAnswers(t *testing.T) {
	s := newChatSetup(t)
	s.usages.err = errors.New("db down")

	if got, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, question); err != nil || got.Text == "" {
		t.Errorf("Ask = %+v, %v; want the answer", got, err)
	}
}

func TestAsk_ExplainerErrorPassesThrough(t *testing.T) {
	s := newChatSetup(t)
	s.explainer.err = tailoring.ErrChatFailed

	if _, err := s.svc.Ask(context.Background(), string(s.posting.ID()), tailoredID, question); !errors.Is(err, tailoring.ErrChatFailed) {
		t.Errorf("err = %v, want ErrChatFailed", err)
	}
}
