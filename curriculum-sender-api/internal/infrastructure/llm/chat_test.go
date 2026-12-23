//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

func TestExplain_SendsTheConversationInTurns(t *testing.T) {
	api := &fakeAPI{text: `{"answer":"A carta usa o highlight 0 da Acme.","skills":["Claude Code"],"highlights":[]}`, stopReason: "end_turn"}
	got, err := api.start(t).Explain(context.Background(), sampleExplainRequest(t))
	if err != nil {
		t.Fatalf("Explain: %v", err)
	}
	if got.Text != "A carta usa o highlight 0 da Acme." || len(got.Proposal.Skills) != 1 {
		t.Errorf("answer = %+v", got)
	}
	if want := (usage.Usage{Model: "claude-opus-5-5", InputTokens: 10, OutputTokens: 20, CostMicroUSD: 440, CostKnown: true}); got.Usage != want {
		t.Errorf("usage = %+v, want %+v", got.Usage, want)
	}

	var sent struct {
		Messages []struct {
			Role    string                  `json:"role"`
			Content []struct{ Text string } `json:"content"`
		} `json:"messages"`
		OutputConfig map[string]any `json:"output_config"`
	}
	if err := json.Unmarshal([]byte(api.raw), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Messages) != 3 || sent.Messages[1].Role != "assistant" || sent.Messages[2].Content[0].Text != "E a carta?" {
		t.Fatalf("messages = %+v", sent.Messages)
	}
	// The context goes in the first user turn (never in the system prompt:
	// the job is third-party text), before the first question.
	first := sent.Messages[0].Content
	if len(first) != 2 || !strings.Contains(first[0].Text, "<tailored_resume>") || first[1].Text != "Por que mudou?" {
		t.Errorf("first turn = %+v", first)
	}
	if _, ok := sent.OutputConfig["format"]; !ok || sent.OutputConfig["effort"] != "medium" {
		t.Errorf("output_config = %v, want the chat schema at medium effort", sent.OutputConfig)
	}
}

func TestExplain_UnusableAnswer(t *testing.T) {
	for _, api := range []*fakeAPI{
		{text: "", stopReason: "refusal"},
		{text: "cut", stopReason: "max_tokens"},
	} {
		if _, err := api.start(t).Explain(context.Background(), sampleExplainRequest(t)); !errors.Is(err, tailoring.ErrChatFailed) {
			t.Errorf("%s: err = %v, want ErrChatFailed", api.stopReason, err)
		}
	}
}
