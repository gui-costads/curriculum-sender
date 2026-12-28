package account

import (
	"context"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// Hasher turns a password into what can be stored, and checks it. Both are
// slow on purpose and may wait for their turn, so they take ctx; when too
// many are waiting already, they return ErrBusy.
type Hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	// Verify matches nothing when hash is empty, but takes as long as with a
	// real one: the time must not reveal that an e-mail has no Account.
	Verify(ctx context.Context, password, hash string) (bool, error)
}

// Repository keeps Accounts and pending Invitations. It is read before
// anyone is identified, so it does not take the Owner from the context.
type Repository interface {
	// UnclaimedOwner returns the only Owner without an Account, or
	// ErrNoExistingData.
	UnclaimedOwner(ctx context.Context) (owner.ID, error)
	// SaveInvitation replaces pending ones for the same e-mail or Owner. It
	// returns ErrEmailTaken if the e-mail already has an Account.
	SaveInvitation(ctx context.Context, inv Invitation) error
	// FindInvitation returns ErrInvitationInvalid when there is none.
	FindInvitation(ctx context.Context, hash TokenHash) (Invitation, error)
	// Create stores the Account and spends the Invitation, both or neither.
	// It returns ErrInvitationInvalid if someone spent it first.
	Create(ctx context.Context, a Account, spent TokenHash) error
	// FindByEmail returns ErrNotFound when there is none.
	FindByEmail(ctx context.Context, e Email) (Account, error)
	FindByOwner(ctx context.Context, id owner.ID) (Account, error)
	// SetDisabled stores whether the Account is disabled; disabling also
	// ends its Sessions, Challenges and RecoveryLink.
	SetDisabled(ctx context.Context, a Account) error
	// SetMonthlyLimit stores what the Account may spend per month, in
	// millionths of a dollar.
	SetMonthlyLimit(ctx context.Context, id owner.ID, microUSD int64) error
	// SaveRecoveryLink replaces the pending one of the same Account.
	SaveRecoveryLink(ctx context.Context, r RecoveryLink) error
	// FindRecoveryLink returns ErrRecoveryInvalid when there is none.
	FindRecoveryLink(ctx context.Context, hash TokenHash) (RecoveryLink, error)
	// ResetPassword spends the link, stores the password, ends every Session
	// and Challenge and, if the link says so, removes the second factor: all
	// or nothing. It returns ErrRecoveryInvalid if the link was spent first.
	ResetPassword(ctx context.Context, r RecoveryLink, passwordHash, address string, at time.Time) error
}

// SessionRepository keeps Sessions and the security log.
type SessionRepository interface {
	// BeginAttempt asks rule about the recent mistakes and, if it agrees,
	// records the Attempt as one more mistake, both as a single step:
	// simultaneous attempts are counted one by one. AcceptPassword turns it
	// into a success.
	BeginAttempt(ctx context.Context, a Attempt, rule AttemptRule) (id int64, err error)
	HasSecondFactor(ctx context.Context, id owner.ID) (bool, error)
	// AcceptPassword stores the Challenge and marks the Attempt as a success.
	// It returns ErrCredentials if the Account was disabled or its password
	// changed meanwhile.
	AcceptPassword(ctx context.Context, attemptID int64, a Account, c Challenge) error
	// FindChallenge returns ErrChallengeInvalid when there is none. It does
	// not check the time (Challenge.Check).
	FindChallenge(ctx context.Context, hash TokenHash) (Challenge, Email, error)
	// BeginCode is BeginAttempt for a second-factor code.
	BeginCode(ctx context.Context, id owner.ID, address string, at time.Time, rule func(Failures) error) (attemptID int64, err error)
	// SignIn spends the Challenge, stores what the code changed and the
	// Session, ends the previous one (zero: none) and marks the attempt as a
	// success: all or nothing. It returns ErrChallengeInvalid if the Challenge
	// is gone, and ErrCodeInvalid if the code was used by another request.
	SignIn(ctx context.Context, attemptID int64, c TokenHash, step SecondStep, s Session, previous TokenHash) error
	// FindSession returns ErrSessionInvalid when there is none or the
	// Account is disabled. It does not check the dates (Session.Check).
	FindSession(ctx context.Context, hash TokenHash) (Session, Email, error)
	TouchSession(ctx context.Context, hash TokenHash, at time.Time) error
	// SignOut ends the Session, if there is one.
	SignOut(ctx context.Context, hash TokenHash, address string, at time.Time) error
}
