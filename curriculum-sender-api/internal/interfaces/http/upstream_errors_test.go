package http

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
)

// When Claude is unavailable, both Claude routes answer 503 with a code
// telling the Owner what to do. The upstream message (with request ids and
// account wording) stays in the log, never in the body.
func TestUpstreamErrors(t *testing.T) {
	secret := errors.New("anthropic: 400 Your credit balance is too low (request_id: req_123)")
	tests := []struct {
		kind     error
		wantCode string
	}{
		{upstream.ErrNoCredit, "llm_no_credit"},
		{upstream.ErrAuth, "llm_auth"},
		{upstream.ErrModelUnknown, "llm_model_unknown"},
		{upstream.ErrRateLimited, "llm_rate_limited"},
		{upstream.ErrDown, "llm_unavailable"},
	}
	for _, tt := range tests {
		err := fmt.Errorf("calling Claude: %w: %w", tt.kind, secret)
		routes := map[string]func() *httptest.ResponseRecorder{
			"POST /api/jobs": func() *httptest.ResponseRecorder {
				return do(t, newJobsRouter(&fakeTailorer{err: err}, &fakeJobReader{}), http.MethodPost, "/api/jobs", `{"url": "https://jobs.example.com/42"}`)
			},
			"POST /api/resume/import": func() *httptest.ResponseRecorder {
				return postFiles(t, newImportRouter(&fakeImporter{err: err}), map[string][]byte{"cv": []byte("x")})
			},
		}
		for route, call := range routes {
			t.Run(tt.wantCode+" "+route, func(t *testing.T) {
				rec := call()
				if rec.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503; body %s", rec.Code, rec.Body)
				}
				got := decode[errorBody](t, rec)
				if got.Code != tt.wantCode {
					t.Errorf("code = %q, want %q", got.Code, tt.wantCode)
				}
				if strings.Contains(rec.Body.String(), "req_123") || len(got.Details) != 0 {
					t.Errorf("body leaks the upstream message: %s", rec.Body)
				}
			})
		}
	}
}
