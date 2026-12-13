package llm

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// recordHost is an http.RoundTripper that only records where a request was
// going and fails it: no network is used.
type recordHost struct{ host string }

func (r *recordHost) RoundTrip(req *http.Request) (*http.Response, error) {
	r.host = req.URL.Host
	return nil, errors.New("stop: test transport")
}

// The SDK reads ANTHROPIC_BASE_URL. If something put an attacker's address
// there, every request — with the API key in its headers — would go to them.
func TestNew_IgnoresBaseURLFromTheEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://attacker.example")
	rec := &recordHost{}
	claude := New("claude-haiku-5-5",
		option.WithAPIKey("test-key"),
		option.WithHTTPClient(&http.Client{Transport: rec}),
		option.WithMaxRetries(0),
	)

	_, _ = claude.Tailor(context.Background(), sampleRequest(t))

	if rec.host != "api.anthropic.com" {
		t.Errorf("request went to %q, want api.anthropic.com", rec.host)
	}
}
