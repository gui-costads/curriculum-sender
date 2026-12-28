package llm

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// Explain implements tailoring.Explainer. The conversation goes as real
// turns; the data goes in the first user turn, before the first question —
// never in the system prompt, which would give third-party text (the job)
// the weight of our instructions.
func (c *Claude) Explain(ctx context.Context, req tailoring.ExplainRequest) (tailoring.Answer, error) {
	data, err := chatContext(req)
	if err != nil {
		return tailoring.Answer{}, err
	}
	msgs := make([]anthropic.BetaMessageParam, len(req.Messages))
	for i, m := range req.Messages {
		block := anthropic.NewBetaTextBlock(m.Text)
		switch {
		case i == 0:
			msgs[i] = anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(data), block)
		case m.Role == tailoring.RoleAssistant:
			msgs[i] = anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: []anthropic.BetaContentBlockParamUnion{block}}}
		default:
			msgs[i] = anthropic.NewBetaUserMessage(block)
		}
	}
	text, spent, err := c.send(ctx, anthropic.BetaMessageNewParams{
		System:   []anthropic.BetaTextBlockParam{{Text: chatSystemPrompt}},
		Messages: msgs,
		OutputConfig: anthropic.BetaOutputConfigParam{
			// Explaining asks for less reasoning than rewriting under strict
			// rules (and costs less per question).
			Effort: anthropic.BetaOutputConfigEffortMedium,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: chatSchema},
		},
	}, tailoring.ErrChatFailed)
	if err != nil {
		return tailoring.Answer{Usage: spent}, err
	}
	answer, err := parseChat(text)
	if err != nil {
		return tailoring.Answer{Usage: spent}, err
	}
	answer.Usage = spent
	return answer, nil
}
