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

// Before tailoring, the LLM may ask the Owner what it is unsure about: what
// to emphasise, what to leave out, the tone. The answers are Guidance. They
// steer the rewrite and are never a source of facts: only the ResumeVersion
// is, so DetectFabrication treats the answers like the job's text.

// Question is one doubt of the LLM, with why it asks.
type Question struct {
	Text   string
	Reason string
}

// Guidance is a question the Owner answered.
type Guidance struct {
	Question string
	Answer   string
}

// Limits, counted in characters: one round of a few short questions.
const (
	MaxQuestions      = 5
	MaxQuestionLength = 500
	MaxAnswerLength   = 1000
)

var (
	ErrInvalidGuidance = errors.New("invalid guidance")
	// ErrQuestionsFailed means Claude gave no usable answer (refused, cut off).
	ErrQuestionsFailed = errors.New("could not prepare the questions")

	errGuidanceTooMany  = domainerr.New(ErrInvalidGuidance, fmt.Sprintf("at most %d answers", MaxQuestions))
	errGuidanceBlank    = domainerr.New(ErrInvalidGuidance, "a question or an answer is blank")
	errGuidanceQuestion = domainerr.New(ErrInvalidGuidance, fmt.Sprintf("a question has at most %d characters", MaxQuestionLength))
	errGuidanceAnswer   = domainerr.New(ErrInvalidGuidance, fmt.Sprintf("an answer has at most %d characters", MaxAnswerLength))
)

// ValidateGuidance checks the answers before they are sent (and paid for).
// None is valid: the questions are optional.
func ValidateGuidance(gs []Guidance) error {
	if len(gs) > MaxQuestions {
		return errGuidanceTooMany
	}
	for _, g := range gs {
		switch {
		case strings.TrimSpace(g.Question) == "" || strings.TrimSpace(g.Answer) == "":
			return errGuidanceBlank
		case utf8.RuneCountInString(g.Question) > MaxQuestionLength:
			return errGuidanceQuestion
		case utf8.RuneCountInString(g.Answer) > MaxAnswerLength:
			return errGuidanceAnswer
		}
	}
	return nil
}

// UsableQuestions keeps the questions whose answer ValidateGuidance accepts:
// not blank, not too long, the first MaxQuestions.
func UsableQuestions(qs []Question) []Question {
	var usable []Question
	for _, q := range qs {
		q.Text, q.Reason = strings.TrimSpace(q.Text), strings.TrimSpace(q.Reason)
		if q.Text == "" || utf8.RuneCountInString(q.Text) > MaxQuestionLength {
			continue
		}
		if usable = append(usable, q); len(usable) == MaxQuestions {
			break
		}
	}
	return usable
}

// untrustedText is everything that may not add facts to a tailored resume:
// the job's text and the questions and answers. One per line, so the term
// check sees where each one starts.
func untrustedText(desc job.Description, gs []Guidance) string {
	var b strings.Builder
	b.WriteString(desc.String())
	for _, g := range gs {
		b.WriteString("\n" + g.Question + "\n" + g.Answer)
	}
	return b.String()
}

// QuestionRequest is what the LLM reads to find its doubts.
type QuestionRequest struct {
	Resume resume.Resume
	Job    job.Description
}

// Questions is what the LLM asks (none when it has no doubts) and its cost.
type Questions struct {
	List  []Question
	Usage usage.Usage
}

// Questioner is the port that asks before tailoring (implemented with Claude).
type Questioner interface {
	AskQuestions(ctx context.Context, req QuestionRequest) (Questions, error)
}
