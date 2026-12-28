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
	// SetDisabled stores whether the Account is disabled; disabling also
	// ends its Sessions.
	SetDisabled(ctx context.Context, a Account) error
}

// SessionRepository keeps Sessions and the security log.
type SessionRepository interface {
	// BeginAttempt asks rule about the recent mistakes and, if it agrees,
	// records the Attempt as one more mistake, both as a single step:
	// simultaneous attempts are counted one by one. SignIn turns it into a
	// success.
	BeginAttempt(ctx context.Context, a Attempt, rule AttemptRule) (id int64, err error)
	// SignIn stores the Session, ends the previous one (zero: none) and marks
	// the Attempt as a success. It returns ErrCredentials if the Account was
	// disabled meanwhile.
	SignIn(ctx context.Context, attemptID int64, s Session, previous TokenHash) error
	// FindSession returns ErrSessionInvalid when there is none or the
	// Account is disabled. It does not check the dates (Session.Check).
	FindSession(ctx context.Context, hash TokenHash) (Session, Email, error)
	TouchSession(ctx context.Context, hash TokenHash, at time.Time) error
	// SignOut ends the Session, if there is one.
	SignOut(ctx context.Context, hash TokenHash, address string, at time.Time) error
}
