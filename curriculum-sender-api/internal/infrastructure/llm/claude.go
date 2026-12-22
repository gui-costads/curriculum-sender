package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// DefaultModel is used when ANTHROPIC_MODEL is not set.
const DefaultModel = "claude-opus-5-5"

// Claude is the adapter for both ports that use the LLM: tailoring.Tailor
// (ResumeTailor) and resume.Converter (import). One client, one way of
// calling the API (ask).
type Claude struct {
	client anthropic.Client
	model  string
}

// New builds the adapter. Without options the client reads ANTHROPIC_API_KEY
// (or an `ant auth login` profile); tests pass option.WithBaseURL to point it
// at a fake server.
//
// The base URL is pinned to the official API, ahead of opts: the SDK would
// otherwise take ANTHROPIC_BASE_URL from the environment, and anything that
// managed to set it would receive the API key with every request. A test's
// option.WithBaseURL still wins because it comes later.
func New(model string, opts ...option.RequestOption) *Claude {
	pinned := append([]option.RequestOption{option.WithBaseURL(OfficialBaseURL)}, opts...)
	return &Claude{client: anthropic.NewClient(pinned...), model: model}
}

// OfficialBaseURL is the only address the API key is sent to.
const OfficialBaseURL = "https://api.anthropic.com/"

// Compile-time checks that *Claude satisfies both ports: Go interfaces are
// implicit, so these lines are what make a mismatch fail the build here.
var (
	_ tailoring.Tailor = (*Claude)(nil)
	_ resume.Converter = (*Claude)(nil)
)

// ask sends one request whose answer must match the schema (structured
// outputs) and returns the answer's text and what the request consumed. An
// unusable answer (refused, cut off, not matching the schema) is wrapped
// with failed, the caller's domain error. Network errors, 429 and 5xx are
// retried by the SDK itself before an error comes back.
func (c *Claude) ask(ctx context.Context, system string, content []anthropic.BetaContentBlockParamUnion, s schema, failed error) (string, usage.Usage, error) {
	return c.send(ctx, anthropic.BetaMessageNewParams{
		System:   []anthropic.BetaTextBlockParam{{Text: system}},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(content...)},
		OutputConfig: anthropic.BetaOutputConfigParam{
			// Careful work under strict rules benefits from more reasoning
			// than this model's default ("medium").
			Effort: anthropic.BetaOutputConfigEffortHigh,
			// Structured outputs: the answer is guaranteed to match the schema.
			Format: anthropic.BetaJSONOutputFormatParam{Schema: s},
		},
	}, failed)
}

// send makes one call with the model, the token limit and the fallback of
// this adapter, and reads only an answer that ended normally.
func (c *Claude) send(ctx context.Context, params anthropic.BetaMessageNewParams, failed error) (string, usage.Usage, error) {
	params.Model = c.model
	params.MaxTokens = 16000
	if serverFallback(c.model) {
		// If a safety classifier declines, another model answers in the same
		// call; its answer still goes through the same checks.
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	resp, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return "", usage.Usage{}, classify(fmt.Errorf("calling Claude: %w", err))
	}

	spent := usageOf(resp) // a refused or cut-off answer is billed too
	// Only an answer that ended normally is read. Any other stop reason —
	// refused, cut off, schema_enforcement_failed (models later than Claude
	// 5.5: the output never matched the schema) or one added later — means
	// the text is not known to be whole, even if it happens to parse.
	switch resp.StopReason {
	case anthropic.BetaStopReasonEndTurn:
	case anthropic.BetaStopReasonRefusal:
		return "", spent, fmt.Errorf("%w: Claude refused the request (%s)", failed, resp.StopDetails.Category)
	case anthropic.BetaStopReasonMaxTokens:
		return "", spent, fmt.Errorf("%w: answer cut off at max_tokens", failed)
	default:
		return "", spent, fmt.Errorf("%w: answer stopped with %q", failed, resp.StopReason)
	}

	var text strings.Builder
	for _, block := range resp.Content {
		if b, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(b.Text)
		}
	}
	return text.String(), spent, nil
}
