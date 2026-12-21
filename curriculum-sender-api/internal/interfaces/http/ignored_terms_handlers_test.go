package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// fakeIgnoredTerms stores the list through the real constructor, so the
// handler sees the same normalization and errors as in production.
type fakeIgnoredTerms struct{ list tailoring.IgnoredTerms }

func (f *fakeIgnoredTerms) IgnoredTerms(context.Context) (tailoring.IgnoredTerms, error) {
	return f.list, nil
}

func (f *fakeIgnoredTerms) SaveIgnoredTerms(_ context.Context, raw []string) (tailoring.IgnoredTerms, error) {
	t, err := tailoring.NewIgnoredTerms(raw)
	if err == nil {
		f.list = t
	}
	return t, err
}

func newIgnoredRouter(f *fakeIgnoredTerms) http.Handler {
	s := testServices()
	s.Ignored = f
	return NewRouter(s, testConfig)
}

func TestIgnoredTerms_GetEmpty(t *testing.T) {
	rec := do(t, newIgnoredRouter(&fakeIgnoredTerms{}), http.MethodGet, "/api/coverage/ignored-terms", "")

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"terms":[]}` {
		t.Errorf("got %d %s, want 200 with an empty list (not null)", rec.Code, rec.Body)
	}
}

func TestIgnoredTerms_PutThenGet(t *testing.T) {
	router := newIgnoredRouter(&fakeIgnoredTerms{})

	put := do(t, router, http.MethodPut, "/api/coverage/ignored-terms", `{"terms": ["Linkedin", " linkedin", "Estapar"]}`)
	if put.Code != http.StatusOK || strings.TrimSpace(put.Body.String()) != `{"terms":["Estapar","Linkedin"]}` {
		t.Errorf("PUT = %d %s, want 200 with the list as stored", put.Code, put.Body)
	}
	get := do(t, router, http.MethodGet, "/api/coverage/ignored-terms", "")
	if strings.TrimSpace(get.Body.String()) != `{"terms":["Estapar","Linkedin"]}` {
		t.Errorf("GET = %s", get.Body)
	}
}

func TestIgnoredTerms_PutInvalid(t *testing.T) {
	tests := map[string]struct {
		body string
		want int
	}{
		"not the expected JSON": {`{"terms": "Linkedin"}`, http.StatusBadRequest},
		"unknown field":         {`{"terms": [], "extra": 1}`, http.StatusBadRequest},
		"term too long":         {`{"terms": ["` + strings.Repeat("a", 101) + `"]}`, http.StatusUnprocessableEntity},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := do(t, newIgnoredRouter(&fakeIgnoredTerms{}), http.MethodPut, "/api/coverage/ignored-terms", tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}
