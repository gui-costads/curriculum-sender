package llm

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// AskQuestions implements tailoring.Questioner.
func (c *Claude) AskQuestions(ctx context.Context, req tailoring.QuestionRequest) (tailoring.Questions, error) {
	msg, err := questionMessage(req)
	if err != nil {
		return tailoring.Questions{}, err
	}
	text, spent, err := c.send(ctx, anthropic.BetaMessageNewParams{
		System:   []anthropic.BetaTextBlockParam{{Text: questionSystemPrompt}},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(msg))},
		OutputConfig: anthropic.BetaOutputConfigParam{
			// Finding doubts needs less reasoning than rewriting under strict
			// rules, and the Owner is waiting to answer.
			Effort: anthropic.BetaOutputConfigEffortMedium,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: questionSchema},
		},
	}, tailoring.ErrQuestionsFailed)
	if err != nil {
		return tailoring.Questions{Usage: spent}, err
	}
	list, err := parseQuestions(text)
	if err != nil {
		return tailoring.Questions{Usage: spent}, err
	}
	return tailoring.Questions{List: list, Usage: spent}, nil
}
