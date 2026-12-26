package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// ownerRecorder answers GET /api/usage/monthly and keeps who it acted as.
type ownerRecorder struct{ got owner.ID }

func (r *ownerRecorder) MonthlyTotals(ctx context.Context) (_ []usage.MonthlyTotal, err error) {
	r.got, err = owner.FromContext(ctx)
	return nil, err
}

func TestRouter_ActsAsTheIdentifiedOwner(t *testing.T) {
	rec := &ownerRecorder{}
	s, cfg, id := testServices(), testConfig, owner.NewID()
	s.Usage = rec
	cfg.Owner = func(*http.Request) (owner.ID, error) { return id, nil }

	if res := send(NewRouter(s, cfg), http.MethodGet, "/api/usage/monthly", "", nil); res.Code != http.StatusOK || rec.got != id {
		t.Errorf("status %d as %q, want 200 as %q", res.Code, rec.got, id)
	}
}

// Fail closed: nothing runs when the Owner cannot be identified, and the
// reason stays in the log.
func TestRouter_RefusesWhenTheOwnerIsUnknown(t *testing.T) {
	s, cfg := testServices(), testConfig
	rec := &ownerRecorder{}
	s.Usage = rec
	cfg.Owner = func(*http.Request) (owner.ID, error) { return "", errors.New("secret detail") }

	res := send(NewRouter(s, cfg), http.MethodGet, "/api/usage/monthly", "", nil)
	if res.Code != http.StatusInternalServerError || strings.Contains(res.Body.String(), "secret") || rec.got != "" {
		t.Errorf("got %d %s", res.Code, res.Body)
	}
	if res := send(NewRouter(s, cfg), http.MethodGet, "/health", "", nil); res.Code != http.StatusOK {
		t.Errorf("/health needs no Owner, got %d", res.Code)
	}
}
