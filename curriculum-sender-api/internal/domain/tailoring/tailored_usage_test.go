package tailoring

import (
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

func TestTailoredResume_KeepsUsage(t *testing.T) {
	posting, version, desc := fixtures(t)
	u := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 9000, OutputTokens: 3000, CostMicroUSD: 2400, CostKnown: true}

	tr, err := NewTailoredResume(posting, version, desc, nil, Result{Content: tailored(t), Usage: u}, time.Now())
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

	u := usage.Usage{Model: "claude-opus-5-5", InputTokens: 1, OutputTokens: 1}
	with := tr.WithUsage(u)
	if got, ok := with.Usage(); !ok || got != u {
		t.Errorf("WithUsage: Usage() = %+v, %v", got, ok)
	}
	if _, ok := tr.Usage(); ok {
		t.Error("WithUsage changed the original: a TailoredResume is immutable")
	}
}
