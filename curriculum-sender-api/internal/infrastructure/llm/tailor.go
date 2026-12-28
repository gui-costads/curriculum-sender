package llm

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// Tailor implements tailoring.Tailor. It does not retry on Fabrication:
// that rule lives in the use case.
func (c *Claude) Tailor(ctx context.Context, req tailoring.Request) (tailoring.Result, error) {
	msg, err := userMessage(req)
	if err != nil {
		return tailoring.Result{}, err
	}
	text, spent, err := c.ask(ctx, systemPrompt,
		[]anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(msg)},
		tailorSchema, tailoring.ErrTailorFailed)
	if err != nil {
		return tailoring.Result{Usage: spent}, err
	}
	result, err := parseOutput(text)
	if err != nil {
		return tailoring.Result{Usage: spent}, err
	}
	result.Usage = spent
	return result, nil
}
