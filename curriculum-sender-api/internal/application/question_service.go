package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// QuestionUsages records what each round of questions cost (the questions
// are not saved, but they were paid for).
type QuestionUsages interface {
	SaveQuestions(ctx context.Context, u usage.Usage, at time.Time) error
}

// QuestionService lets the LLM ask the Owner about a job before tailoring.
type QuestionService struct {
	resumes    resume.Repository
	fetcher    job.Fetcher
	questioner tailoring.Questioner
	usages     QuestionUsages
	now        func() time.Time
}

func NewQuestionService(resumes resume.Repository, fetcher job.Fetcher, questioner tailoring.Questioner, usages QuestionUsages, now func() time.Time) *QuestionService {
	return &QuestionService{resumes: resumes, fetcher: fetcher, questioner: questioner, usages: usages, now: now}
}

// QuestionInput is the job, as in TailorInput: a link and, optionally, the
// pasted text.
type QuestionInput struct {
	URL         string
	Description string
}

// AskBeforeTailoring returns the LLM's doubts about tailoring the active
// ResumeVersion for the job. Nothing but the cost is saved.
func (s *QuestionService) AskBeforeTailoring(ctx context.Context, in QuestionInput) (tailoring.Questions, error) {
	u, err := job.ParseURL(in.URL)
	if err != nil {
		return tailoring.Questions{}, err
	}
	version, err := s.resumes.Latest(ctx)
	if err != nil {
		return tailoring.Questions{}, fmt.Errorf("loading the active resume: %w", err)
	}
	desc, err := describeJob(ctx, s.fetcher, u, in.Description)
	if err != nil {
		return tailoring.Questions{}, err
	}
	qs, err := s.questioner.AskQuestions(ctx, tailoring.QuestionRequest{Resume: version.Content(), Job: desc})
	if err != nil {
		return tailoring.Questions{}, err
	}
	qs.List = tailoring.UsableQuestions(qs.List)
	if err := s.usages.SaveQuestions(ctx, qs.Usage, s.now()); err != nil {
		slog.Warn("could not record the questions' usage", "error", err)
	}
	return qs, nil
}
