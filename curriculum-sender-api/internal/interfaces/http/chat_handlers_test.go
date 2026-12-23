package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeChat struct {
	answer                application.ChatReply
	err                   error
	gotPosting, gotTailor string
	gotMessages           []tailoring.ChatMessage
}

func (f *fakeChat) Ask(_ context.Context, postingID, tailoredID string, msgs []tailoring.ChatMessage) (application.ChatReply, error) {
	f.gotPosting, f.gotTailor, f.gotMessages = postingID, tailoredID, msgs
	return f.answer, f.err
}

const chatPath = "/api/jobs/" + letterPostingID + "/tailored-resumes/" + letterTailoredID + "/chat"

func newChatRouter(f *fakeChat) http.Handler {
	s := testServices()
	s.Chat = f
	return NewRouter(s, testConfig)
}

func TestChat_Answers(t *testing.T) {
	f := &fakeChat{answer: application.ChatReply{
		Text:  "Foi reescrito do highlight 0.",
		Usage: usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 200, CostMicroUSD: 500, CostKnown: true},
	}}
	rec := do(t, newChatRouter(f), http.MethodPost, chatPath,
		`{"messages":[{"role":"user","text":"Por que?"},{"role":"assistant","text":"Porque sim."},{"role":"user","text":"E?"}]}`)

	want := `{"answer":"Foi reescrito do highlight 0.","suggestions":[],"usage":{"model":"claude-haiku-5-5","inputTokens":4000,"outputTokens":200,"costMicroUsd":500}}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	wantMsgs := []tailoring.ChatMessage{{Role: "user", Text: "Por que?"}, {Role: "assistant", Text: "Porque sim."}, {Role: "user", Text: "E?"}}
	if f.gotPosting != letterPostingID || f.gotTailor != letterTailoredID || !reflect.DeepEqual(f.gotMessages, wantMsgs) {
		t.Errorf("use case got %q %q %+v", f.gotPosting, f.gotTailor, f.gotMessages)
	}
}

func TestChat_BringsSuggestions(t *testing.T) {
	start, err := resume.ParseYearMonth("2025-07")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeChat{answer: application.ChatReply{Text: "Confira.", Suggestions: []tailoring.Suggestion{
		{Text: "Claude Code"},
		{Text: "Usei AWS.", Experience: &resume.ExperienceRef{Company: "Acme", Role: "Dev", Start: start}, Unstated: []string{"AWS"}},
	}}}
	rec := do(t, newChatRouter(f), http.MethodPost, chatPath, `{"messages":[{"role":"user","text":"Uso o Claude Code"}]}`)

	want := `"suggestions":[{"text":"Claude Code","unstated":[]},{"text":"Usei AWS.","experience":{"company":"Acme","role":"Dev","startDate":"2025-07"},"unstated":["AWS"]}]`
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
		t.Errorf("got %d %s\nwant %s", rec.Code, rec.Body, want)
	}
}

func TestChat_RejectsBadBodies(t *testing.T) {
	for _, body := range []string{
		`{"messages":[{"role":"user","text":"?","extra":1}]}`, // unknown field
		`{"messages":"?"}`,
		`not json`,
	} {
		f := &fakeChat{}
		if rec := do(t, newChatRouter(f), http.MethodPost, chatPath, body); rec.Code != http.StatusBadRequest || f.gotPosting != "" {
			t.Errorf("%s: got %d, want 400 without calling the use case", body, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, chatPath, strings.NewReader(`{"messages":[]}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	newChatRouter(&fakeChat{}).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: got %d, want 415", rec.Code)
	}
}

func TestChat_Errors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		want   string
	}{
		{tailoring.ValidateChat(nil), http.StatusUnprocessableEntity, `"chat is invalid"`},
		{tailoring.ErrChatFailed, http.StatusBadGateway, `"code":"chat_failed"`},
		{tailoring.ErrNotFound, http.StatusNotFound, ""},
		{upstream.ErrRateLimited, http.StatusServiceUnavailable, `"code":"llm_rate_limited"`},
	}
	for _, tt := range tests {
		rec := do(t, newChatRouter(&fakeChat{err: tt.err}), http.MethodPost, chatPath, `{"messages":[{"role":"user","text":"?"}]}`)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%v: got %d %s, want %d %s", tt.err, rec.Code, rec.Body, tt.status, tt.want)
		}
	}
}
