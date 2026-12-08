package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// DefaultModel is used when ANTHROPIC_MODEL is not set.
const DefaultModel = "claude-opus-5-5"

// Tailor implements tailoring.Tailor with Claude. It does not retry on
// Fabrication (that rule lives in the use case); network errors, 429 and 5xx
// are retried by the SDK itself.
type Tailor struct {
	client anthropic.Client
	model  string
}

// New builds the adapter. Without options the client reads ANTHROPIC_API_KEY
// (or an `ant auth login` profile); tests pass option.WithBaseURL to point it
// at a fake server.
func New(model string, opts ...option.RequestOption) *Tailor {
	return &Tailor{client: anthropic.NewClient(opts...), model: model}
}

// Compile-time check that *Tailor satisfies the port: Go interfaces are
// implicit, so this line is what makes a mismatch fail the build here.
var _ tailoring.Tailor = (*Tailor)(nil)

func (t *Tailor) Tailor(ctx context.Context, req tailoring.Request) (tailoring.Result, error) {
	msg, err := userMessage(req)
	if err != nil {
		return tailoring.Result{}, err
	}

	resp, err := t.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     t.model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(msg))},
		OutputConfig: anthropic.BetaOutputConfigParam{
			// A careful rewrite under strict rules benefits from more
			// reasoning than this model's default ("medium").
			Effort: anthropic.BetaOutputConfigEffortHigh,
			// Structured outputs: the answer is guaranteed to match the schema.
			Format: anthropic.BetaJSONOutputFormatParam{Schema: json.RawMessage(outputSchema)},
		},
		// If a safety classifier declines, another model answers in the same
		// call; its answer still goes through DetectFabrication.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return tailoring.Result{}, fmt.Errorf("calling Claude: %w", err)
	}

	switch resp.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return tailoring.Result{}, fmt.Errorf("%w: Claude refused the request (%s)", tailoring.ErrTailorFailed, resp.StopDetails.Category)
	case anthropic.BetaStopReasonMaxTokens:
		return tailoring.Result{}, fmt.Errorf("%w: answer cut off at max_tokens", tailoring.ErrTailorFailed)
	}

	var text strings.Builder
	for _, block := range resp.Content {
		if b, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(b.Text)
		}
	}
	return parseOutput(text.String())
}
