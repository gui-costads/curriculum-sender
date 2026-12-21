package usage

import "testing"

func TestUsage_Add(t *testing.T) {
	first := Usage{Model: "claude-haiku-5-5", InputTokens: 1000, OutputTokens: 200, CostMicroUSD: 200, CostKnown: true}
	retry := Usage{Model: "claude-haiku-5-5", InputTokens: 1500, OutputTokens: 300, CostMicroUSD: 300, CostKnown: true}

	got := first.Add(retry)

	want := Usage{Model: "claude-haiku-5-5", InputTokens: 2500, OutputTokens: 500, CostMicroUSD: 500, CostKnown: true}
	if got != want {
		t.Errorf("Add = %+v, want %+v", got, want)
	}
}

// One call at an unknown price makes the total unknown: a partial sum
// shown as the cost would be wrong.
func TestUsage_AddUnknownCost(t *testing.T) {
	known := Usage{Model: "claude-haiku-5-5", InputTokens: 10, OutputTokens: 1, CostMicroUSD: 1, CostKnown: true}
	unknown := Usage{Model: "claude-new-9", InputTokens: 10, OutputTokens: 1}

	got := known.Add(unknown)

	if got.CostKnown || got.CostMicroUSD != 0 {
		t.Errorf("cost = %d known=%v, want unknown", got.CostMicroUSD, got.CostKnown)
	}
	if got.Model != "claude-new-9" || got.InputTokens != 20 {
		t.Errorf("Add = %+v: want the latest model and the tokens summed", got)
	}
}

// The zero Usage is "nothing yet": adding to it gives the other one, so a
// loop can start from it.
func TestUsage_AddToZero(t *testing.T) {
	u := Usage{Model: "claude-opus-5-5", InputTokens: 5, OutputTokens: 5, CostMicroUSD: 120, CostKnown: true}

	if got := (Usage{}).Add(u); got != u {
		t.Errorf("Usage{}.Add = %+v, want %+v", got, u)
	}
}
