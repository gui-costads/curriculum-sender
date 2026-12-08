//go:build llm

package llm

// This test calls the real Claude API and costs tokens (cents per run), so it
// has its own build tag and only runs when asked:
//
//	sh scripts/test.sh llm
//
// It checks the whole chain against the real model: the request is accepted
// (schema, beta, parameters), the answer parses, and it passes the domain's
// fabrication check for a simple resume.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

func TestClaude_TailorsWithoutFabrication(t *testing.T) {
	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = DefaultModel
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	req := sampleRequest(t)
	result, err := New(model).Tailor(ctx, req)
	if err != nil {
		t.Fatalf("Tailor: %v", err)
	}
	t.Logf("result: %+v", result)

	if err := tailoring.DetectFabrication(req.Resume, result.Content, result.Translation()); err != nil {
		t.Errorf("Claude's answer has fabrication:\n%v", err)
	}
}
