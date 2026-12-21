//go:build integration

package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

// With no API key and no `ant auth login` profile, the SDK fails before
// sending anything. That is a credential problem the Owner fixes, so it is
// upstream.ErrAuth (503 llm_auth), not an internal error.
func TestCheck_NoCredentials(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++ }))
	defer srv.Close()
	withoutCredentials(t)

	err := New("claude-opus-5-5", option.WithBaseURL(srv.URL)).Check(context.Background())

	if !errors.Is(err, upstream.ErrAuth) {
		t.Errorf("err = %v, want upstream.ErrAuth", err)
	}
	if requests != 0 {
		t.Errorf("%d requests reached the server without credentials", requests)
	}
}

// withoutCredentials empties every source of the SDK's credential chain for one
// test: the environment variables and the profile folder.
func withoutCredentials(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_PROFILE",
		"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID",
		"ANTHROPIC_IDENTITY_TOKEN_FILE", "ANTHROPIC_IDENTITY_TOKEN",
	} {
		t.Setenv(name, "") // restored after the test...
		os.Unsetenv(name)  // ...but unset during it: empty is not the same as missing
	}
	t.Setenv("ANTHROPIC_CONFIG_DIR", t.TempDir()) // no profile on disk
}
