//go:build integration

package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
)

// Check asks the API about the configured model: a free request that proves
// the key is accepted and the model exists, without generating anything.
func TestCheck(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantKind error // nil = no error expected
		wantErr  bool
	}{
		{"key and model accepted", 200,
			`{"type": "model", "id": "claude-opus-5-5", "display_name": "Claude Opus 5.5", "created_at": "2026-01-01T00:00:00Z"}`,
			nil, false},
		{"key refused", 401,
			`{"type": "error", "error": {"type": "authentication_error", "message": "invalid x-api-key"}}`,
			upstream.ErrAuth, true},
		{"overloaded", 529,
			`{"type": "error", "error": {"type": "overloaded_error", "message": "Overloaded"}}`,
			upstream.ErrDown, true},
		{"unknown model is an error, not Claude being unavailable", 404,
			`{"type": "error", "error": {"type": "not_found_error", "message": "model: claude-typo"}}`,
			nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var method, path string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method, path = r.Method, r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)
			claude := New("claude-opus-5-5", option.WithBaseURL(srv.URL), option.WithAPIKey("test-key"), option.WithMaxRetries(0))

			err := claude.Check(context.Background())

			if method != http.MethodGet || path != "/v1/models/claude-opus-5-5" {
				t.Errorf("request = %s %s, want GET /v1/models/claude-opus-5-5", method, path)
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error: %v", err, tt.wantErr)
			}
			if tt.wantKind != nil && !errors.Is(err, tt.wantKind) {
				t.Errorf("err = %v, want kind %v", err, tt.wantKind)
			}
			if tt.wantErr && tt.wantKind == nil && errors.Is(err, upstream.ErrUnavailable) {
				t.Errorf("err = %v: an unknown model is our configuration, not an unavailable Claude", err)
			}
		})
	}
}
