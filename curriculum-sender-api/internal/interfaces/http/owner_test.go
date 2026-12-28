package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// ownerRecorder answers GET /api/usage/monthly and keeps who it acted as.
type ownerRecorder struct{ got owner.ID }

func (r *ownerRecorder) MonthlyTotals(ctx context.Context) (_ []usage.MonthlyTotal, err error) {
	r.got, err = owner.FromContext(ctx)
	return nil, err
}
func (r *ownerRecorder) CurrentBudget(ctx context.Context) (_ usage.Budget, err error) {
	r.got, err = owner.FromContext(ctx)
	return usage.Budget{}, err
}

func TestRouter_ActsAsTheSessionsOwner(t *testing.T) {
	rec, sessions := &ownerRecorder{}, &fakeSessionManager{owner: owner.NewID()}
	s := testServices()
	s.Usage, s.Sessions = rec, sessions

	res := send(NewRouter(s, testConfig), http.MethodGet, "/api/usage/monthly", "", map[string]string{"Cookie": "__Host-session=TOKEN"})
	if res.Code != http.StatusOK || rec.got != sessions.owner || sessions.token != "TOKEN" {
		t.Errorf("status %d as %q with %q, want 200 as %q", res.Code, rec.got, sessions.token, sessions.owner)
	}
}

// Protected is the default: only the paths in openPaths answer without a
// session, and a new route needs nothing to be protected.
func TestRouter_NeedsASession(t *testing.T) {
	s, rec := testServices(), &ownerRecorder{}
	s.Usage, s.Sessions = rec, &fakeSessionManager{err: account.ErrSessionInvalid}
	h := NewRouter(s, testConfig)

	for _, route := range []string{
		"PUT /api/resume", "GET /api/resume", "POST /api/resume/additions", "GET /api/resume/versions/1", "POST /api/resume/import",
		"POST /api/jobs", "GET /api/jobs", "POST /api/jobs/questions", "GET /api/jobs/1",
		"POST /api/jobs/1/tailored-resumes/1/cover-letters", "POST /api/jobs/1/tailored-resumes/1/chat",
		"GET /api/coverage/ignored-terms", "PUT /api/coverage/ignored-terms", "GET /api/llm/status", "GET /api/usage/monthly",
		"GET /api/unknown", "GET /%61pi/usage/monthly", "GET /api/session/", "GET /api/session/../usage/monthly",
	} {
		method, path, _ := strings.Cut(route, " ")
		res := send(h, method, path, "{}", map[string]string{"Content-Type": "application/json"})
		if res.Code != http.StatusUnauthorized || decodeError(t, res).Code != "signed_out" {
			t.Errorf("%s without a session = %d %s, want 401 signed_out", route, res.Code, res.Body)
		}
	}
	if rec.got != "" {
		t.Errorf("a refused request ran as %q", rec.got)
	}
	if res := send(h, http.MethodGet, "/health", "", nil); res.Code != http.StatusOK {
		t.Errorf("/health needs no session, got %d", res.Code)
	}
}

// Fail closed: when the session cannot be checked nothing runs, and the
// reason stays in the log.
func TestRouter_RefusesWhenTheSessionCannotBeChecked(t *testing.T) {
	s, rec := testServices(), &ownerRecorder{}
	s.Usage, s.Sessions = rec, &fakeSessionManager{err: errors.New("secret detail")}

	res := send(NewRouter(s, testConfig), http.MethodGet, "/api/usage/monthly", "", nil)
	if res.Code != http.StatusInternalServerError || strings.Contains(res.Body.String(), "secret") || rec.got != "" {
		t.Errorf("got %d %s", res.Code, res.Body)
	}
}
