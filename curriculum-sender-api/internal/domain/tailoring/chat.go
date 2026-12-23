package tailoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// The chat explains a TailoredResume: the Owner asks why something changed
// and the LLM answers comparing it with the ResumeVersion, the job and the
// cover letter. The Owner may also tell a fact the resume lacks, and the
// answer then brings Suggestions to add to it. The chat itself changes
// nothing and nothing it says is saved — only what each answer cost. The conversation lives in the Owner's page and comes
// whole with each question, so the API keeps no state.

// ChatRole says who wrote a message. Only these two: a "system" message
// sent by the client would be an instruction channel.
type ChatRole string

const (
	RoleOwner     ChatRole = "user"
	RoleAssistant ChatRole = "assistant"
)

type ChatMessage struct {
	Role ChatRole
	Text string
}

// Limits: each question sends the whole conversation, so its size is what
// each answer costs. 20 messages of 2,000 characters is ~10k tokens at most.
const (
	MaxChatMessages      = 20
	MaxChatMessageLength = 2000
)

var (
	ErrInvalidChat = errors.New("invalid chat")
	// ErrChatFailed means Claude gave no usable answer (refused, cut off).
	ErrChatFailed = errors.New("could not answer the question")

	errChatEmpty     = domainerr.New(ErrInvalidChat, "the chat has no messages")
	errChatTooLong   = domainerr.New(ErrInvalidChat, fmt.Sprintf("at most %d messages; start a new conversation", MaxChatMessages))
	errChatOrder     = domainerr.New(ErrInvalidChat, "messages must alternate, starting and ending with the Owner's question")
	errChatRole      = domainerr.New(ErrInvalidChat, `a message's role is "user" or "assistant"`)
	errChatBlank     = domainerr.New(ErrInvalidChat, "a message is blank")
	errChatTextLimit = domainerr.New(ErrInvalidChat, fmt.Sprintf("a message has at most %d characters", MaxChatMessageLength))
)

// ValidateChat checks a conversation before it is sent (and paid for).
func ValidateChat(msgs []ChatMessage) error {
	switch {
	case len(msgs) == 0:
		return errChatEmpty
	case len(msgs) > MaxChatMessages:
		return errChatTooLong
	}
	for i, m := range msgs {
		if m.Role != RoleOwner && m.Role != RoleAssistant {
			return errChatRole
		}
		// Even positions are the Owner's: alternating, starting with a question.
		if (i%2 == 0) != (m.Role == RoleOwner) {
			return errChatOrder
		}
		if strings.TrimSpace(m.Text) == "" {
			return errChatBlank
		}
		if utf8.RuneCountInString(m.Text) > MaxChatMessageLength {
			return errChatTextLimit
		}
	}
	if msgs[len(msgs)-1].Role != RoleOwner {
		return errChatOrder
	}
	return nil
}

// ExplainRequest is everything the answer may draw on.
type ExplainRequest struct {
	Resume   resume.Resume // the ResumeVersion the tailored resume used
	Tailored Content
	Job      job.Description
	JobTitle string
	Company  string
	Guidance []Guidance // what the Owner asked for before it was generated
	// Letter is the latest cover letter, nil when there is none.
	Letter   []Paragraph
	Messages []ChatMessage
}

type Answer struct {
	Text string
	// Proposal is what the LLM would add to the base resume, as it came;
	// ReviewProposal turns it into what the Owner sees.
	Proposal Proposal
	Usage    usage.Usage
}

// Explainer is the port the chat needs (implemented with Claude).
type Explainer interface {
	Explain(ctx context.Context, req ExplainRequest) (Answer, error)
}
