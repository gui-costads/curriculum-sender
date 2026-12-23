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

// ChatUsages records what each chat answer cost (the chat itself is not
// saved, but it was paid for).
type ChatUsages interface {
	SaveChat(ctx context.Context, u usage.Usage, at time.Time) error
}

// ChatService answers the Owner's questions about one TailoredResume.
type ChatService struct {
	jobs      job.Repository
	tailored  tailoring.Repository
	resumes   resume.Repository
	letters   tailoring.CoverLetterRepository
	explainer tailoring.Explainer
	usages    ChatUsages
	now       func() time.Time
}

func NewChatService(
	jobs job.Repository,
	tailored tailoring.Repository,
	resumes resume.Repository,
	letters tailoring.CoverLetterRepository,
	explainer tailoring.Explainer,
	usages ChatUsages,
	now func() time.Time,
) *ChatService {
	return &ChatService{jobs: jobs, tailored: tailored, resumes: resumes, letters: letters, explainer: explainer, usages: usages, now: now}
}

// ChatReply is the answer plus what the Owner may add to the base resume.
type ChatReply struct {
	Text        string
	Suggestions []tailoring.Suggestion
	Usage       usage.Usage
}

// Ask answers the last question of the conversation. The conversation is
// checked first, so an invalid one costs nothing.
func (s *ChatService) Ask(ctx context.Context, rawPostingID, rawTailoredID string, msgs []tailoring.ChatMessage) (ChatReply, error) {
	if err := tailoring.ValidateChat(msgs); err != nil {
		return ChatReply{}, err
	}
	posting, tr, err := findTailored(ctx, s.jobs, s.tailored, rawPostingID, rawTailoredID)
	if err != nil {
		return ChatReply{}, err
	}
	version, err := s.resumes.ByNumber(ctx, tr.ResumeVersion())
	if err != nil {
		return ChatReply{}, fmt.Errorf("loading resume version %d: %w", tr.ResumeVersion(), err)
	}
	letters, err := s.letters.LatestByTailoredResumes(ctx, []tailoring.ID{tr.ID()})
	if err != nil {
		return ChatReply{}, err
	}
	req := tailoring.ExplainRequest{
		Resume: version.Content(), Tailored: tr.Content(), Job: tr.JobDescription(),
		JobTitle: posting.Title(), Company: posting.Company(), Guidance: tr.Guidance(), Messages: msgs,
	}
	if letter, ok := letters[tr.ID()]; ok {
		req.Letter = letter.Paragraphs()
	}
	answer, err := s.explainer.Explain(ctx, req)
	if err != nil {
		return ChatReply{}, err
	}
	if err := s.usages.SaveChat(ctx, answer.Usage, s.now()); err != nil {
		slog.Warn("could not record the chat answer's usage", "error", err)
	}
	return ChatReply{
		Text:        answer.Text,
		Suggestions: tailoring.ReviewProposal(req.Resume, msgs, answer.Proposal),
		Usage:       answer.Usage,
	}, nil
}
