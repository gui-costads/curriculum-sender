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

const validLetter = `{"jobLanguage": "en", "resumeLanguage": "en", "paragraphs": [
  {"text": "I am applying for the Go Developer position at Example.", "sources": []},
  {"text": "At Acme I built the billing API in Go.", "sources": [{"section": "experiences", "entry": 0, "highlight": 0}]}]}`

func TestWriteCoverLetter_SendsTheLetterRequest(t *testing.T) {
	api := &fakeAPI{text: validLetter, stopReason: "end_turn"}
	got, err := api.start(t).WriteCoverLetter(context.Background(), sampleLetterRequest(t))
	if err != nil {
		t.Fatalf("WriteCoverLetter: %v", err)
	}
	if len(got.Paragraphs) != 2 || got.Paragraphs[1].Sources[0] != (tailoring.HighlightRef{}) {
		t.Errorf("result = %+v", got)
	}
	if want := (usage.Usage{Model: "claude-opus-5-5", InputTokens: 10, OutputTokens: 20, CostMicroUSD: 440, CostKnown: true}); got.Usage != want {
		t.Errorf("usage = %+v, want %+v", got.Usage, want)
	}
	system, _ := json.Marshal(api.body["system"])
	if !strings.Contains(string(system), "cover letter") {
		t.Errorf("not the letter prompt: %s", system)
	}
	// The SDK escapes < as \u003c in the body: read the message decoded.
	var sent struct {
		Messages []struct {
			Content []struct{ Text string } `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal([]byte(api.raw), &sent)
	if !strings.Contains(api.raw, `"paragraphs"`) || len(sent.Messages) == 0 || !strings.Contains(sent.Messages[0].Content[0].Text, "<company>Example</company>") {
		t.Errorf("request lacks the letter schema or the company: %s", api.raw)
	}
}

func TestWriteCoverLetter_UnusableAnswer(t *testing.T) {
	for _, api := range []*fakeAPI{
		{text: "", stopReason: "refusal"},
		{text: validLetter, stopReason: "max_tokens"},
		{text: "Dear hiring manager", stopReason: "end_turn"},
	} {
		if _, err := api.start(t).WriteCoverLetter(context.Background(), sampleLetterRequest(t)); !errors.Is(err, tailoring.ErrLetterFailed) {
			t.Errorf("%s: err = %v, want ErrLetterFailed", api.stopReason, err)
		}
	}
}
