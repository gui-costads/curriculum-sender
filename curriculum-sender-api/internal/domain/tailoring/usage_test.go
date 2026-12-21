package tailoring

import (
	"testing"
	"time"
)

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

func TestTailoredResume_KeepsUsage(t *testing.T) {
	posting, version, desc := fixtures(t)
	u := Usage{Model: "claude-haiku-5-5", InputTokens: 9000, OutputTokens: 3000, CostMicroUSD: 2400, CostKnown: true}

	tr, err := NewTailoredResume(posting, version, desc, Result{Content: tailored(t), Usage: u}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := tr.Usage(); !ok || got != u {
		t.Errorf("Usage() = %+v, %v; want %+v, true", got, ok, u)
	}
}

// Tailored resumes saved before usage was recorded have none: the page
// shows nothing rather than a cost of zero.
func TestTailoredResume_WithoutUsage(t *testing.T) {
	tr, err := RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", "6f1c3e1a-0000-4000-8000-000000000002", 1, "We use Go.", tailored(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tr.Usage(); ok {
		t.Error("Usage() ok = true for a record without usage")
	}

	u := Usage{Model: "claude-opus-5-5", InputTokens: 1, OutputTokens: 1}
	with := tr.WithUsage(u)
	if got, ok := with.Usage(); !ok || got != u {
		t.Errorf("WithUsage: Usage() = %+v, %v", got, ok)
	}
	if _, ok := tr.Usage(); ok {
		t.Error("WithUsage changed the original: a TailoredResume is immutable")
	}
}
