package llm

import (
	"regexp"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// price is a model's list price in millionths of a dollar per million
// tokens ($4 / MTok = 4_000_000): integers, so sums do not drift.
type price struct{ input, output int64 }

// prices come from https://platform.claude.com/docs/en/about-claude/pricing
// (read on 2026-12-21), Claude API, global routing, no batch or fast mode
// — how this project calls it. Update this table when prices change; a
// model missing here shows its tokens with an unknown cost, never a
// wrong one.
var prices = map[string]price{
	"claude-fable-5-2":  {8_000_000, 40_000_000},
	"claude-mythos-5-2": {8_000_000, 40_000_000},
	"claude-fable-5-1":  {10_000_000, 50_000_000},
	"claude-mythos-5-1": {10_000_000, 50_000_000},
	"claude-fable-5":    {10_000_000, 50_000_000},
	"claude-mythos-5":   {10_000_000, 50_000_000},
	"claude-opus-5-6":   {4_000_000, 20_000_000},
	"claude-opus-5-5":   {4_000_000, 20_000_000},
	"claude-opus-5":     {5_000_000, 25_000_000},
	"claude-opus-4-8":   {5_000_000, 25_000_000},
	"claude-opus-4-7":   {5_000_000, 25_000_000},
	"claude-opus-4-6":   {5_000_000, 25_000_000},
	"claude-sonnet-5-6": {2_000_000, 10_000_000},
	"claude-sonnet-5-5": {2_000_000, 10_000_000},
	"claude-sonnet-5":   {2_000_000, 10_000_000},
	"claude-sonnet-4-6": {3_000_000, 15_000_000},
	"claude-haiku-5-5":  {100_000, 500_000},
	"claude-haiku-4-5":  {1_000_000, 5_000_000},
}

// PriceKnown says whether the configured model is in the table.
func (c *Claude) PriceKnown() bool {
	_, ok := prices[undated(c.model)]
	return ok
}

// Charge is what a call counts against a spending limit. With an unknown
// cost, every token is counted at the dearest price of the table: never free.
func (c *Claude) Charge(u usage.Usage) int64 {
	if u.CostKnown {
		return u.CostMicroUSD
	}
	var dearest int64
	for _, p := range prices {
		dearest = max(dearest, p.input, p.output)
	}
	return ((u.InputTokens+u.OutputTokens)*dearest + 999_999) / 1_000_000
}

var dateSuffix = regexp.MustCompile(`-\d{8}$`)

// undated takes the date off a model's full name: claude-haiku-4-5-20251001
// is billed as claude-haiku-4-5.
func undated(model string) string { return dateSuffix.ReplaceAllString(model, "") }

// Claude Haiku 5.5 charges more for a request whose prompt is over 100,000
// tokens (each request on its own).
const haikuLongPrompt = 100_000

var haikuLongPrice = price{500_000, 2_500_000}

// attempt is one model's run inside a request.
type attempt struct {
	model                 string
	input, output, cached int64
}

// usageOf reads what one request consumed. With server-side fallback, each
// model that ran is billed at its own price and listed in
// usage.iterations (the top-level usage only covers the last one); without
// it, the top-level usage is the whole request.
func usageOf(m *anthropic.BetaMessage) usage.Usage {
	var attempts []attempt
	for _, it := range m.Usage.Iterations {
		attempts = append(attempts, attempt{string(it.Model), it.InputTokens, it.OutputTokens,
			it.CacheReadInputTokens + it.CacheCreationInputTokens})
	}
	if len(attempts) == 0 {
		attempts = []attempt{{string(m.Model), m.Usage.InputTokens, m.Usage.OutputTokens,
			m.Usage.CacheReadInputTokens + m.Usage.CacheCreationInputTokens}}
	}

	u := usage.Usage{Model: string(m.Model), CostKnown: true}
	for _, a := range attempts {
		u.InputTokens += a.input
		u.OutputTokens += a.output
		cost, ok := costOf(a)
		u.CostMicroUSD += cost
		u.CostKnown = u.CostKnown && ok
	}
	if !u.CostKnown {
		u.CostMicroUSD = 0
	}
	return u
}

// costOf prices one attempt, rounded to the nearest millionth of a dollar.
// Not known: a model without a price, or prompt caching (not used here;
// its prices are not in the table).
func costOf(a attempt) (int64, bool) {
	p, ok := prices[undated(a.model)]
	if !ok || a.cached > 0 {
		return 0, false
	}
	if undated(a.model) == "claude-haiku-5-5" && a.input > haikuLongPrompt {
		p = haikuLongPrice
	}
	return (a.input*p.input + a.output*p.output + 500_000) / 1_000_000, true
}
