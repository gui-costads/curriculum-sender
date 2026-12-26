package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// SessionService signs people in and out and says who a Session belongs to.
type SessionService struct {
	accounts account.Repository
	sessions account.SessionRepository
	hasher   account.Hasher
	now      func() time.Time
}

func NewSessionService(accounts account.Repository, sessions account.SessionRepository, hasher account.Hasher, now func() time.Time) *SessionService {
	return &SessionService{accounts: accounts, sessions: sessions, hasher: hasher, now: now}
}

// SignIn is a request to sign in.
type SignIn struct {
	Email, Password string
	Address         string // where it comes from, to slow down guessing
	PreviousToken   string // the browser's current session, if any: it ends
}

// SignedIn carries the new Session's token, a secret for the cookie only.
type SignedIn struct{ Token, Email string }

// CurrentSession is who is signed in.
type CurrentSession struct {
	OwnerID owner.ID
	Email   string
}

// SignIn checks the password and starts a Session. Every refusal is
// account.ErrCredentials after the same work, except having to wait.
func (s *SessionService) SignIn(ctx context.Context, in SignIn) (SignedIn, error) {
	email, err := account.ParseEmail(in.Email)
	if err != nil {
		return SignedIn{}, account.ErrCredentials
	}
	// Zero (no ID, no hash) when the e-mail has no Account.
	a, err := s.accounts.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, account.ErrNotFound) {
		return SignedIn{}, fmt.Errorf("finding the account: %w", err)
	}
	now := s.now()
	attempt, err := s.sessions.BeginAttempt(ctx, account.NewAttempt(email, a.OwnerID(), in.Address, now),
		func(person, address account.Failures) error { return account.CheckAttempt(person, address, now) })
	if err != nil {
		return SignedIn{}, err
	}
	ok, err := s.hasher.Verify(ctx, in.Password, a.PasswordHash())
	if err != nil {
		return SignedIn{}, fmt.Errorf("checking the password: %w", err)
	}
	if !ok || !a.Active() {
		return SignedIn{}, account.ErrCredentials
	}
	session, token := account.NewSession(a.OwnerID(), now)
	var previous account.TokenHash
	if in.PreviousToken != "" {
		previous = account.HashToken(in.PreviousToken)
	}
	if err := s.sessions.SignIn(ctx, attempt, session, previous); err != nil {
		return SignedIn{}, err
	}
	return SignedIn{Token: token, Email: a.Email().String()}, nil
}

// Current returns who holds the token, or account.ErrSessionInvalid.
func (s *SessionService) Current(ctx context.Context, token string) (CurrentSession, error) {
	session, email, err := s.sessions.FindSession(ctx, account.HashToken(token))
	if err != nil {
		return CurrentSession{}, err
	}
	now := s.now()
	if err := session.Check(now); err != nil {
		return CurrentSession{}, err
	}
	if session.NeedsTouch(now) {
		if err := s.sessions.TouchSession(ctx, session.TokenHash(), now); err != nil {
			return CurrentSession{}, fmt.Errorf("recording the session's use: %w", err)
		}
	}
	return CurrentSession{OwnerID: session.OwnerID(), Email: email.String()}, nil
}

// SignOut ends the token's Session; one that no longer exists is fine.
func (s *SessionService) SignOut(ctx context.Context, token, address string) error {
	return s.sessions.SignOut(ctx, account.HashToken(token), address, s.now())
}
