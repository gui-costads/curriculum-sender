package llm

import (
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

func message(t *testing.T, body string) *anthropic.BetaMessage {
	t.Helper()
	var m anthropic.BetaMessage
	if err := m.UnmarshalJSON([]byte(body)); err != nil {
		t.Fatal(err)
	}
	return &m
}

// Costs worked out by hand from the prices page (2026-12-21), in
// millionths of a dollar: tokens × $/MTok.
func TestUsageOf(t *testing.T) {
	tests := []struct {
		name string
		body string
		want usage.Usage
	}{
		{"Haiku 5.5: 10,000 in × $0.10 + 2,000 out × $0.50",
			`{"model":"claude-haiku-5-5","usage":{"input_tokens":10000,"output_tokens":2000}}`,
			usage.Usage{Model: "claude-haiku-5-5", InputTokens: 10000, OutputTokens: 2000, CostMicroUSD: 2000, CostKnown: true}},
		{"Haiku 5.5 over 100,000 prompt tokens: the higher prices ($0.50 / $2.50)",
			`{"model":"claude-haiku-5-5","usage":{"input_tokens":150000,"output_tokens":1000}}`,
			usage.Usage{Model: "claude-haiku-5-5", InputTokens: 150000, OutputTokens: 1000, CostMicroUSD: 77500, CostKnown: true}},
		{"Opus 5.5: 3,000 in × $4 + 1,500 out × $20",
			`{"model":"claude-opus-5-5","usage":{"input_tokens":3000,"output_tokens":1500}}`,
			usage.Usage{Model: "claude-opus-5-5", InputTokens: 3000, OutputTokens: 1500, CostMicroUSD: 42000, CostKnown: true}},
		// The example of the server-side fallback docs: the model that declined
		// is billed too, each attempt at its own model's price.
		{"server-side fallback: every attempt, each at its model's price",
			`{"model":"claude-opus-4-8","usage":{"input_tokens":412,"output_tokens":264,"iterations":[
				{"type":"message","model":"claude-opus-5-5","input_tokens":535,"output_tokens":0},
				{"type":"fallback_message","model":"claude-opus-4-8","input_tokens":412,"output_tokens":264}]}}`,
			usage.Usage{Model: "claude-opus-4-8", InputTokens: 947, OutputTokens: 264, CostMicroUSD: 535*4 + 412*5 + 264*25, CostKnown: true}},
		{"unknown model: tokens kept, cost unknown",
			`{"model":"claude-future-9","usage":{"input_tokens":100,"output_tokens":10}}`,
			usage.Usage{Model: "claude-future-9", InputTokens: 100, OutputTokens: 10}},
		// No prompt caching is used yet; if it shows up, a cost without the
		// cache prices would be wrong, so it is unknown instead.
		{"cache tokens: cost unknown",
			`{"model":"claude-haiku-5-5","usage":{"input_tokens":100,"output_tokens":10,"cache_read_input_tokens":5000}}`,
			usage.Usage{Model: "claude-haiku-5-5", InputTokens: 100, OutputTokens: 10}},
		{"rounds to the nearest millionth",
			`{"model":"claude-haiku-5-5","usage":{"input_tokens":15,"output_tokens":0}}`,
			usage.Usage{Model: "claude-haiku-5-5", InputTokens: 15, CostMicroUSD: 2, CostKnown: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usageOf(message(t, tt.body)); got != tt.want {
				t.Errorf("usageOf = %+v\nwant      %+v", got, tt.want)
			}
		})
	}
}

func TestPriceKnown(t *testing.T) {
	for model, want := range map[string]bool{"claude-haiku-5-5": true, "claude-haiku-4-5-20251001": true, "claude-new-9": false, "": false} {
		if got := (&Claude{model: model}).PriceKnown(); got != want {
			t.Errorf("PriceKnown(%q) = %v", model, got)
		}
	}
}

// An unknown cost counts at the dearest price: $50 per million tokens.
func TestCharge(t *testing.T) {
	c := &Claude{}
	if got := c.Charge(usage.Usage{InputTokens: 9, CostMicroUSD: 440, CostKnown: true}); got != 440 {
		t.Errorf("known = %d", got)
	}
	if got := c.Charge(usage.Usage{InputTokens: 600, OutputTokens: 400}); got != 50_000 {
		t.Errorf("unknown = %d, want 50000", got)
	}
}
