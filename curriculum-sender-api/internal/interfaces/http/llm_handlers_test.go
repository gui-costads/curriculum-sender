package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
)

type fakeChecker struct{ err error }

func (f fakeChecker) Check(context.Context) error { return f.err }

func newLLMRouter(c LLMChecker) http.Handler {
	s := testServices()
	s.LLM = c
	return NewRouter(s, testConfig)
}

// GET /api/llm/status lets the front warn about the key before the Owner
// sends a job: same 503 codes as the routes that call Claude.
func TestLLMStatus(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		rec := do(t, newLLMRouter(fakeChecker{}), http.MethodGet, "/api/llm/status", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
		}
		if got := decode[map[string]string](t, rec); got["status"] != "ok" {
			t.Errorf("body = %v, want status ok", got)
		}
	})

	t.Run("unavailable has the code and no upstream message", func(t *testing.T) {
		err := fmt.Errorf("checking Claude: %w: %w", upstream.ErrAuth, errors.New("401 invalid x-api-key (request_id: req_9)"))
		rec := do(t, newLLMRouter(fakeChecker{err: err}), http.MethodGet, "/api/llm/status", "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503; body %s", rec.Code, rec.Body)
		}
		if got := decode[errorBody](t, rec); got.Code != "llm_auth" {
			t.Errorf("code = %q, want llm_auth", got.Code)
		}
		if strings.Contains(rec.Body.String(), "req_9") {
			t.Errorf("body leaks the upstream message: %s", rec.Body)
		}
	})

	t.Run("anything else is a 500 with the detail only in the log", func(t *testing.T) {
		err := errors.New("checking Claude: 404 model: claude-typo")
		rec := do(t, newLLMRouter(fakeChecker{err: err}), http.MethodGet, "/api/llm/status", "")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500; body %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "claude-typo") {
			t.Errorf("body leaks the error: %s", rec.Body)
		}
	})
}
