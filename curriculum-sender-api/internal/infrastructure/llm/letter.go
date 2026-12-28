package llm

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// WriteCoverLetter implements tailoring.CoverLetterWriter. The single new
// attempt after Fabrication is the use case's rule, as with Tailor.
func (c *Claude) WriteCoverLetter(ctx context.Context, req tailoring.LetterRequest) (tailoring.LetterResult, error) {
	msg, err := letterMessage(req)
	if err != nil {
		return tailoring.LetterResult{}, err
	}
	text, spent, err := c.ask(ctx, letterSystemPrompt,
		[]anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(msg)},
		letterSchema, tailoring.ErrLetterFailed)
	if err != nil {
		return tailoring.LetterResult{Usage: spent}, err
	}
	result, err := parseLetter(text)
	if err != nil {
		return tailoring.LetterResult{Usage: spent}, err
	}
	result.Usage = spent
	return result, nil
}
