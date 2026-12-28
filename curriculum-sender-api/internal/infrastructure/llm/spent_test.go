//go:build integration

package llm

import (
	"context"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// A useless answer was billed: every port says how much, along with the error.
func TestClaude_FailedAnswersTellWhatTheyCost(t *testing.T) {
	for name, answer := range map[string]fakeAPI{
		"cut off":  {text: "{", stopReason: "max_tokens"},
		"not JSON": {text: "Sure!", stopReason: "end_turn"},
	} {
		claude, ctx := answer.start(t), context.Background()
		for port, call := range map[string]func() (usage.Usage, error){
			"tailor": func() (usage.Usage, error) { r, err := claude.Tailor(ctx, sampleRequest(t)); return r.Usage, err },
			"letter": func() (usage.Usage, error) {
				r, err := claude.WriteCoverLetter(ctx, tailoring.LetterRequest{})
				return r.Usage, err
			},
			"questions": func() (usage.Usage, error) {
				r, err := claude.AskQuestions(ctx, tailoring.QuestionRequest{})
				return r.Usage, err
			},
			"import": func() (usage.Usage, error) { _, u, err := claude.Convert(ctx, sampleDocs()); return u, err },
			"chat": func() (usage.Usage, error) {
				r, err := claude.Explain(ctx, tailoring.ExplainRequest{Messages: []tailoring.ChatMessage{{Role: tailoring.RoleOwner, Text: "Why?"}}})
				return r.Usage, err
			},
		} {
			if u, err := call(); err == nil || u.CostMicroUSD != 440 {
				t.Errorf("%s, %s: usage %+v, error %v", port, name, u, err)
			}
		}
	}
}
