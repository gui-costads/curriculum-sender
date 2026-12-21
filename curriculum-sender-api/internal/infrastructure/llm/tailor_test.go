//go:build integration

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

const validAnswer = `{"jobTitle": "Go Developer", "company": "Example", "jobLanguage": "en", "resumeLanguage": "en",
 "resume": {"name": "Ada", "headline": "Go Developer", "summary": "",
  "contact": {"email": "", "phone": "", "location": "", "links": []}, "skills": [],
  "experiences": [{"company": "Acme", "role": "Developer", "startDate": "2022-01", "endDate": null,
                   "highlights": [{"text": "Built a billing API in Go", "source": 0}]}],
  "education": [], "certifications": [], "languages": []}}`

// fakeAPI imitates POST /v1/messages: it records the request and answers
// with a message whose text and stop_reason are given.
type fakeAPI struct {
	status     int
	errorBody  string // with status: the error body; "" = a generic api_error
	text       string
	stopReason string
	model      string // the model the adapter is built with; "" = claude-opus-5-5

	body   map[string]any
	raw    string // the request body as sent (keeps the key order)
	header http.Header
}

func (f *fakeAPI) start(t *testing.T) *Claude {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &f.body)
		f.raw = string(raw)
		f.header = r.Header.Clone()

		w.Header().Set("Content-Type", "application/json")
		if f.status != 0 {
			w.WriteHeader(f.status)
			body := f.errorBody
			if body == "" {
				body = `{"type": "error", "error": {"type": "api_error", "message": "boom"}}`
			}
			_, _ = io.WriteString(w, body)
			return
		}
		text, _ := json.Marshal(f.text)
		_, _ = io.WriteString(w, `{"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		  "content": [{"type": "text", "text": `+string(text)+`}],
		  "stop_reason": "`+f.stopReason+`", "stop_sequence": null,
		  "usage": {"input_tokens": 10, "output_tokens": 20}}`)
	}))
	t.Cleanup(srv.Close)
	model := f.model
	if model == "" {
		model = "claude-opus-5-5"
	}
	return New(model,
		option.WithBaseURL(srv.URL),
		option.WithAPIKey("test-key"),
		option.WithMaxRetries(0),
	)
}

func TestTailor_SendsTheRequestWeDesigned(t *testing.T) {
	api := &fakeAPI{text: validAnswer, stopReason: "end_turn"}
	tailor := api.start(t)

	if _, err := tailor.Tailor(context.Background(), sampleRequest(t)); err != nil {
		t.Fatalf("Tailor: %v", err)
	}

	if api.body["model"] != "claude-opus-5-5" {
		t.Errorf("model = %v", api.body["model"])
	}
	cfg, _ := api.body["output_config"].(map[string]any)
	if cfg["effort"] != "high" {
		t.Errorf("effort = %v, want high", cfg["effort"])
	}
	format, _ := cfg["format"].(map[string]any)
	if format["type"] != "json_schema" || format["schema"] == nil {
		t.Errorf("format = %v, want the json_schema output", format)
	}
	if api.body["fallbacks"] != "default" {
		t.Errorf("fallbacks = %v, want \"default\"", api.body["fallbacks"])
	}
	if beta := api.header.Get("anthropic-beta"); !strings.Contains(beta, "server-side-fallback") {
		t.Errorf("anthropic-beta = %q, want the server-side fallback beta", beta)
	}
	system, _ := json.Marshal(api.body["system"])
	if !strings.Contains(string(system), "may only contain what the person wrote") {
		t.Errorf("system prompt lacks the no-fabrication rules: %s", system)
	}
	messages, _ := json.Marshal(api.body["messages"])
	if !strings.Contains(string(messages), "Hiring a Go developer in Recife.") {
		t.Errorf("messages lack the job description: %s", messages)
	}
}

// The schema reaches the API in the order it is written: the SDK encodes
// it with the same json.Marshaler (see schema.go for why the order matters).
func TestTailor_SendsTheSchemaInWrittenOrder(t *testing.T) {
	api := &fakeAPI{text: validAnswer, stopReason: "end_turn"}
	if _, err := api.start(t).Tailor(context.Background(), sampleRequest(t)); err != nil {
		t.Fatal(err)
	}
	text, source := strings.Index(api.raw, `"text":{"type":"string"}`), strings.Index(api.raw, `"source":{"type":"integer"}`)
	if text < 0 || source < 0 || source < text {
		t.Errorf("highlight schema not sent as {text, source}: text at %d, source at %d", text, source)
	}
}

func TestTailor_LeavesTheFallbackOutForModelsWithoutIt(t *testing.T) {
	api := &fakeAPI{text: validAnswer, stopReason: "end_turn", model: "claude-haiku-5-5"}
	tailor := api.start(t)

	if _, err := tailor.Tailor(context.Background(), sampleRequest(t)); err != nil {
		t.Fatalf("Tailor: %v", err)
	}

	if api.body["model"] != "claude-haiku-5-5" {
		t.Errorf("model = %v", api.body["model"])
	}
	if _, ok := api.body["fallbacks"]; ok {
		t.Errorf("fallbacks = %v, want the field left out", api.body["fallbacks"])
	}
	if beta := api.header.Get("anthropic-beta"); strings.Contains(beta, "server-side-fallback") {
		t.Errorf("anthropic-beta = %q, want no fallback beta", beta)
	}
}

func TestTailor_ParsesTheAnswer(t *testing.T) {
	api := &fakeAPI{text: validAnswer, stopReason: "end_turn"}
	got, err := api.start(t).Tailor(context.Background(), sampleRequest(t))
	if err != nil {
		t.Fatalf("Tailor: %v", err)
	}
	if got.JobTitle != "Go Developer" || got.Content.Experiences[0].Highlights[0].Text != "Built a billing API in Go" {
		t.Errorf("result = %+v", got)
	}
	// The fake answers 10 input and 20 output tokens from claude-opus-5-5:
	// 10 × $4 + 20 × $20 per million = 440 millionths of a dollar.
	want := usage.Usage{Model: "claude-opus-5-5", InputTokens: 10, OutputTokens: 20, CostMicroUSD: 440, CostKnown: true}
	if got.Usage != want {
		t.Errorf("Usage = %+v, want %+v", got.Usage, want)
	}
}

func TestTailor_Failures(t *testing.T) {
	tests := []struct {
		name        string
		api         fakeAPI
		wantFailed  bool // tailoring.ErrTailorFailed (answer unusable) vs. other error (API down)
		wantMessage string
	}{
		{"refusal", fakeAPI{text: "", stopReason: "refusal"}, true, "refused"},
		{"truncated", fakeAPI{text: `{"jobTitle": "Go`, stopReason: "max_tokens"}, true, "max_tokens"},
		{"not JSON", fakeAPI{text: "Sure! Here it is", stopReason: "end_turn"}, true, "JSON"},
		// Models later than Claude 5.5 can stop when the output never matches
		// the schema; whatever text came back is not trusted, even if it parses.
		{"schema never matched", fakeAPI{text: validAnswer, stopReason: "schema_enforcement_failed"}, true, "schema_enforcement_failed"},
		// Any stop reason other than end_turn: the answer is not known to be whole.
		{"unexpected stop reason", fakeAPI{text: validAnswer, stopReason: "pause_turn"}, true, "pause_turn"},
		{"API error", fakeAPI{status: http.StatusInternalServerError}, false, "500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := tt.api
			_, err := api.start(t).Tailor(context.Background(), sampleRequest(t))
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := errors.Is(err, tailoring.ErrTailorFailed); got != tt.wantFailed {
				t.Errorf("ErrTailorFailed = %v (err %v), want %v", got, err, tt.wantFailed)
			}
			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Errorf("err = %q, want it to mention %q", err, tt.wantMessage)
			}
		})
	}
}

// The SDK error for a real HTTP answer reaches the caller with its upstream
// kind, for both ports.
func TestClaude_UnavailableErrorsHaveAKind(t *testing.T) {
	credit := &fakeAPI{status: 400, errorBody: `{"type": "error", "error": {"type": "invalid_request_error",
	  "message": "Your credit balance is too low to access the Anthropic API."}}`}
	if _, err := credit.start(t).Tailor(context.Background(), sampleRequest(t)); !errors.Is(err, upstream.ErrNoCredit) {
		t.Errorf("Tailor err = %v, want ErrNoCredit", err)
	}
	key := &fakeAPI{status: 401, errorBody: `{"type": "error", "error": {"type": "authentication_error", "message": "invalid x-api-key"}}`}
	if _, _, err := key.start(t).Convert(context.Background(), sampleDocs()); !errors.Is(err, upstream.ErrAuth) {
		t.Errorf("Convert err = %v, want ErrAuth", err)
	}
}
