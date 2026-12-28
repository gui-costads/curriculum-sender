//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

const validDraft = `{"name": "Ada Lovelace", "headline": "", "summary": "",
 "contact": {"email": "ada@example.com", "phone": "", "location": "", "links": []}, "skills": ["Go"],
 "experiences": [{"company": "Acme", "role": "Developer", "startDate": "2022-01", "endDate": null,
                  "highlights": ["Built the billing API in Go"]}],
 "education": [], "certifications": [], "languages": []}`

func TestConvert_SendsDocumentsAndParsesTheDraft(t *testing.T) {
	api := &fakeAPI{text: validDraft, stopReason: "end_turn"}
	claude := api.start(t)

	got, used, err := claude.Convert(context.Background(), sampleDocs())
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	// The import is paid for too: same usage as a tailoring call.
	if want := (usage.Usage{Model: "claude-opus-5-5", InputTokens: 10, OutputTokens: 20, CostMicroUSD: 440, CostKnown: true}); used != want {
		t.Errorf("usage = %+v, want %+v", used, want)
	}
	if got.Name != "Ada Lovelace" || got.Experiences[0].Highlights[0] != "Built the billing API in Go" {
		t.Errorf("draft = %+v", got)
	}

	// The request: the import prompt, the draft schema and both documents.
	system, _ := json.Marshal(api.body["system"])
	if !strings.Contains(string(system), "Never add") {
		t.Errorf("system prompt lacks the no-invention rule: %s", system)
	}
	cfg, _ := api.body["output_config"].(map[string]any)
	format, _ := cfg["format"].(map[string]any)
	schemaJSON, _ := json.Marshal(format["schema"])
	if strings.Contains(string(schemaJSON), "jobTitle") || !strings.Contains(string(schemaJSON), "experiences") {
		t.Errorf("schema is not the draft schema: %s", schemaJSON)
	}
	messages, _ := json.Marshal(api.body["messages"])
	for _, want := range []string{`"type":"document"`, `"media_type":"application/pdf"`, `"title":"cv-pt.docx"`} {
		if !strings.Contains(string(messages), want) {
			t.Errorf("messages lack %s", want)
		}
	}
	if api.body["fallbacks"] != "default" {
		t.Errorf("fallbacks = %v, want \"default\"", api.body["fallbacks"])
	}
}

func TestConvert_Failures(t *testing.T) {
	for name, api := range map[string]fakeAPI{
		"refusal":   {stopReason: "refusal"},
		"truncated": {text: `{"name": "Ad`, stopReason: "max_tokens"},
	} {
		t.Run(name, func(t *testing.T) {
			api := api
			if _, spent, err := api.start(t).Convert(context.Background(), sampleDocs()); !errors.Is(err, resume.ErrConversionFailed) || spent.CostMicroUSD != 440 {
				t.Errorf("err = %v, want ErrConversionFailed", err)
			}
		})
	}
}
