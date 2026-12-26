package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

type fakeSessions struct {
	refuse   error
	attempts []account.Attempt
	sessions map[account.TokenHash]account.Session
	touched  int
	email    account.Email
}

func (f *fakeSessions) BeginAttempt(_ context.Context, a account.Attempt, _ account.AttemptRule) (int64, error) {
	if f.refuse != nil {
		return 0, f.refuse
	}
	f.attempts = append(f.attempts, a)
	return int64(len(f.attempts)), nil
}

func (f *fakeSessions) SignIn(_ context.Context, _ int64, s account.Session, previous account.TokenHash) error {
	delete(f.sessions, previous)
	f.sessions[s.TokenHash()] = s
	return nil
}

func (f *fakeSessions) FindSession(_ context.Context, h account.TokenHash) (account.Session, account.Email, error) {
	s, ok := f.sessions[h]
	if !ok {
		return account.Session{}, account.Email{}, account.ErrSessionInvalid
	}
	return s, f.email, nil
}

func (f *fakeSessions) TouchSession(_ context.Context, h account.TokenHash, at time.Time) error {
	f.touched++
	f.sessions[h] = account.RestoreSession(h, f.sessions[h].OwnerID(), f.sessions[h].CreatedAt(), at)
	return nil
}

func (f *fakeSessions) SignOut(_ context.Context, h account.TokenHash, _ string, _ time.Time) error {
	delete(f.sessions, h)
	return nil
}

func newSessionFixture(t *testing.T, now *time.Time) (*SessionService, *fakeSessions, *fakeAccounts, *fakeHasher) {
	t.Helper()
	accounts, repo, hasher := newAccountFixture(now)
	inv, err := accounts.Invite(context.Background(), "ada@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	a, err := accounts.Accept(context.Background(), inv.Token, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	sessions := &fakeSessions{sessions: map[account.TokenHash]account.Session{}, email: a.Email()}
	return NewSessionService(repo, sessions, hasher, func() time.Time { return *now }), sessions, repo, hasher
}

func TestSessionService_SignInUseAndSignOut(t *testing.T) {
	now := time.Now()
	svc, sessions, repo, _ := newSessionFixture(t, &now)
	ctx := context.Background()
	in, err := svc.SignIn(ctx, SignIn{Email: " Ada@example.com", Password: goodPassword, Address: "203.0.113.7"})
	if err != nil || in.Token == "" || in.Email != "ada@example.com" {
		t.Fatalf("SignIn = %+v, %v", in, err)
	}
	id := repo.accounts["ada@example.com"].OwnerID()
	if a := sessions.attempts[0]; a.OwnerID != id || a.Address != "203.0.113.7" {
		t.Errorf("attempt = %+v", a)
	}
	got, err := svc.Current(ctx, in.Token)
	if err != nil || got.OwnerID != id || got.Email != "ada@example.com" || sessions.touched != 0 {
		t.Errorf("Current = %+v, %v", got, err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := svc.Current(ctx, in.Token); err != nil || sessions.touched != 1 {
		t.Errorf("after 2 h: %v, touched %d times", err, sessions.touched)
	}
	if err := svc.SignOut(ctx, in.Token, "203.0.113.7"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Current(ctx, in.Token); !errors.Is(err, account.ErrSessionInvalid) {
		t.Errorf("after signing out: %v", err)
	}
}

func TestSessionService_ExpiredSession(t *testing.T) {
	now := time.Now()
	svc, sessions, _, _ := newSessionFixture(t, &now)
	in, err := svc.SignIn(context.Background(), SignIn{Email: "ada@example.com", Password: goodPassword})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err := svc.Current(context.Background(), in.Token); !errors.Is(err, account.ErrSessionInvalid) || sessions.touched != 0 {
		t.Errorf("error = %v, touched = %d; an expired session must not come back", err, sessions.touched)
	}
}

// Signing in again in the same browser ends the session it had.
func TestSessionService_SignInReplacesThePreviousSession(t *testing.T) {
	now := time.Now()
	svc, sessions, _, _ := newSessionFixture(t, &now)
	req := SignIn{Email: "ada@example.com", Password: goodPassword}
	first, _ := svc.SignIn(context.Background(), req)
	req.PreviousToken = first.Token
	second, err := svc.SignIn(context.Background(), req)
	if err != nil || second.Token == first.Token || len(sessions.sessions) != 1 {
		t.Errorf("second = %+v, %v; %d sessions, want 1", second, err, len(sessions.sessions))
	}
}

// The three cases must be the same from outside: same error and same work.
func TestSessionService_RefusalsLookTheSame(t *testing.T) {
	now := time.Now()
	for name, req := range map[string]SignIn{
		"wrong password":  {Email: "ada@example.com", Password: "wrong"},
		"unknown e-mail":  {Email: "bia@example.com", Password: goodPassword},
		"disabled, right": {Email: "ada@example.com", Password: goodPassword},
	} {
		t.Run(name, func(t *testing.T) {
			svc, sessions, repo, hasher := newSessionFixture(t, &now)
			if name == "disabled, right" {
				repo.accounts["ada@example.com"] = repo.accounts["ada@example.com"].Disable(now)
			}
			_, err := svc.SignIn(context.Background(), req)
			if err != account.ErrCredentials { // the very same value, with nothing added
				t.Errorf("error = %v, want exactly ErrCredentials", err)
			}
			if hasher.verified != 1 || len(sessions.attempts) != 1 || len(sessions.sessions) != 0 {
				t.Errorf("verified %d, attempts %d, sessions %d; want 1, 1, 0", hasher.verified, len(sessions.attempts), len(sessions.sessions))
			}
		})
	}
}

func TestSessionService_WaitingCostsNothing(t *testing.T) {
	now := time.Now()
	svc, sessions, _, hasher := newSessionFixture(t, &now)
	sessions.refuse = &account.TooManyAttemptsError{RetryAfter: time.Minute}
	var wait *account.TooManyAttemptsError
	if _, err := svc.SignIn(context.Background(), SignIn{Email: "ada@example.com", Password: goodPassword}); !errors.As(err, &wait) || hasher.verified != 0 {
		t.Errorf("error = %v, verified = %d", err, hasher.verified)
	}
	sessions.refuse = nil
	if _, err := svc.SignIn(context.Background(), SignIn{Email: "not an e-mail", Password: "x"}); err != account.ErrCredentials || len(sessions.attempts) != 0 {
		t.Errorf("malformed e-mail: %v", err)
	}
}
