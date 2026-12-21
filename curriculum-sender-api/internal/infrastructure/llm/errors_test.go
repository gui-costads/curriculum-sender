package llm

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
)

// apiError builds the error the SDK returns for an HTTP error response.
func apiError(t *testing.T, status int, body string) error {
	t.Helper()
	e := &anthropic.Error{}
	if err := e.UnmarshalJSON([]byte(body)); err != nil {
		t.Fatal(err)
	}
	e.StatusCode = status
	return fmt.Errorf("calling Claude: %w", e)
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error // nil: left as it was
	}{
		{"no credit (real answer seen on 2026-12-12)", apiError(t, 400,
			`{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API. Please go to Plans & Billing to upgrade or purchase credits."}}`),
			upstream.ErrNoCredit},
		{"spend limit set in the Console", apiError(t, 400,
			`{"type":"error","error":{"type":"invalid_request_error","message":"You have reached your specified API usage limits. You will regain access on 2027-01-01."}}`),
			upstream.ErrNoCredit},
		{"billing error type", apiError(t, 402,
			`{"type":"error","error":{"type":"billing_error","message":"billing"}}`),
			upstream.ErrNoCredit},
		{"contract spend limit", apiError(t, 429,
			`{"type":"error","error":{"type":"rate_limit_error","message":"limit","details":{"error_code":"contract_spend_limit_reached"}}}`),
			upstream.ErrNoCredit},
		{"invalid key", apiError(t, 401,
			`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`),
			upstream.ErrAuth},
		{"key without permission", apiError(t, 403,
			`{"type":"error","error":{"type":"permission_error","message":"not allowed"}}`),
			upstream.ErrAuth},
		{"model that does not exist (real answer of GET /v1/models on 2026-12-21)", apiError(t, 404,
			`{"type":"error","error":{"type":"not_found_error","message":"model: claude-does-not-exist-9"}}`),
			upstream.ErrModelUnknown},
		{"rate limited", apiError(t, 429,
			`{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`),
			upstream.ErrRateLimited},
		{"overloaded", apiError(t, 529,
			`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`),
			upstream.ErrDown},
		{"server error", apiError(t, 500,
			`{"type":"error","error":{"type":"api_error","message":"oops"}}`),
			upstream.ErrDown},
		{"network failure", fmt.Errorf("calling Claude: %w",
			&url.Error{Op: "Post", URL: "https://api.anthropic.com/v1/messages", Err: errors.New("connection refused")}),
			upstream.ErrDown},
		{"other bad request stays a bug of ours", apiError(t, 400,
			`{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens: too large"}}`),
			nil},
		{"the Owner gave up (closed the page)", fmt.Errorf("calling Claude: %w",
			&url.Error{Op: "Post", URL: "https://api.anthropic.com/v1/messages", Err: context.Canceled}),
			nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classify(tt.err)
			if !errors.Is(got, tt.err) {
				t.Errorf("classify() lost the original error: %v", got)
			}
			if tt.want == nil {
				if errors.Is(got, upstream.ErrUnavailable) {
					t.Errorf("classify() = %v, want it left unclassified", got)
				}
				return
			}
			if !errors.Is(got, tt.want) || !errors.Is(got, upstream.ErrUnavailable) {
				t.Errorf("classify() = %v, want %v (and ErrUnavailable)", got, tt.want)
			}
		})
	}
}
