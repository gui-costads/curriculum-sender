package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// QRCode is a drawing of black squares: the path of an SVG with Size units on
// each side. The front puts it on the screen without loading any image.
type QRCode struct {
	Size int
	Path string
}

// DrawQR draws a text as a QR code (qrcode.Draw).
type DrawQR func(text string) (QRCode, error)

// SessionService signs people in, in two steps, and out, and says who a
// Session belongs to.
type SessionService struct {
	accounts account.Repository
	sessions account.SessionRepository
	hasher   account.Hasher
	draw     DrawQR
	now      func() time.Time
	checking turns
}

func NewSessionService(accounts account.Repository, sessions account.SessionRepository, hasher account.Hasher, draw DrawQR, now func() time.Time) *SessionService {
	return &SessionService{accounts: accounts, sessions: sessions, hasher: hasher, draw: draw, now: now}
}

// SignIn is the first step: the password.
type SignIn struct {
	Email, Password string
	Address         string // where it comes from, to slow down guessing
}

// PendingSignIn is a right password waiting for the code.
type PendingSignIn struct {
	Challenge string // a secret, for the cookie only
	Email     string
	Setup     *SecondFactorSetup // set when there is no second factor yet
}

// SecondFactorSetup is what the person puts in the authenticator app. It is
// shown only until the first code is accepted.
type SecondFactorSetup struct {
	Key string
	QR  QRCode
}

// EnterCode is the second step: a code of the app or a recovery code.
type EnterCode struct {
	Challenge, Code, Address string
	PreviousToken            string // the browser's current session, if any: it ends
}

// SignedIn carries the new Session's token, a secret for the cookie only.
type SignedIn struct {
	Token, Email string
	// RecoveryCodes come only after setting up, and cannot be read again.
	RecoveryCodes []string
}

// CurrentSession is who is signed in.
type CurrentSession struct {
	OwnerID owner.ID
	Email   string
}

// SignIn checks the password. Every refusal is account.ErrCredentials after
// the same work, except having to wait. A right one gives no access yet.
func (s *SessionService) SignIn(ctx context.Context, in SignIn) (PendingSignIn, error) {
	email, err := account.ParseEmail(in.Email)
	if err != nil {
		return PendingSignIn{}, account.ErrCredentials
	}
	// Zero (no ID, no hash) when the e-mail has no Account.
	a, err := s.accounts.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, account.ErrNotFound) {
		return PendingSignIn{}, fmt.Errorf("finding the account: %w", err)
	}
	now := s.now()
	try := account.NewAttempt(email, a.OwnerID(), in.Address, now)
	// The network too: by e-mail alone, a stranger could keep the person out.
	done, err := s.checking.take([2]any{try.Subject, try.Network})
	if err != nil {
		return PendingSignIn{}, err
	}
	defer done()
	attempt, err := s.sessions.BeginAttempt(ctx, try,
		func(person, address, network account.Failures) error {
			return account.CheckAttempt(person, address, network, now)
		})
	if err != nil {
		return PendingSignIn{}, err
	}
	ok, err := s.hasher.Verify(ctx, in.Password, a.PasswordHash())
	if err != nil {
		return PendingSignIn{}, fmt.Errorf("checking the password: %w", err)
	}
	if !ok || !a.Active() {
		return PendingSignIn{}, account.ErrCredentials
	}
	enrolled, err := s.sessions.HasSecondFactor(ctx, a.OwnerID())
	if err != nil {
		return PendingSignIn{}, fmt.Errorf("finding the second factor: %w", err)
	}
	challenge, token := account.NewChallenge(a.OwnerID(), enrolled, now)
	pending := PendingSignIn{Challenge: token, Email: a.Email().String()}
	if challenge.Setup() {
		qr, err := s.draw(challenge.Factor().URI(a.Email()))
		if err != nil {
			return PendingSignIn{}, fmt.Errorf("drawing the QR code: %w", err)
		}
		pending.Setup = &SecondFactorSetup{Key: challenge.Factor().Key(), QR: qr}
	}
	if err := s.sessions.AcceptPassword(ctx, attempt, a, challenge); err != nil {
		return PendingSignIn{}, err
	}
	return pending, nil
}

// EnterCode checks the code and starts the Session. A wrong code can be
// corrected with the same Challenge, within the limits.
func (s *SessionService) EnterCode(ctx context.Context, in EnterCode) (SignedIn, error) {
	challenge, email, err := s.sessions.FindChallenge(ctx, account.HashToken(in.Challenge))
	if err != nil {
		return SignedIn{}, err
	}
	now := s.now()
	if err := challenge.Check(now); err != nil {
		return SignedIn{}, err
	}
	attempt, err := s.sessions.BeginCode(ctx, challenge.OwnerID(), in.Address, now,
		func(f account.Failures) error { return account.CheckCodeAttempt(f, now) })
	if err != nil {
		return SignedIn{}, err
	}
	step, codes, err := challenge.Answer(in.Code, now)
	if err != nil {
		return SignedIn{}, err
	}
	session, token := account.NewSession(challenge.OwnerID(), now)
	var previous account.TokenHash
	if in.PreviousToken != "" {
		previous = account.HashToken(in.PreviousToken)
	}
	if err := s.sessions.SignIn(ctx, attempt, challenge.TokenHash(), step, session, previous); err != nil {
		return SignedIn{}, err
	}
	return SignedIn{Token: token, Email: email.String(), RecoveryCodes: codes}, nil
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
