package account

import (
	"context"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// Profile is what "my account" shows its own Owner.
type Profile struct {
	Email         Email
	CreatedAt     time.Time
	RecoveryCodes int // how many are left
	Sessions      []OpenSession
	Events        []Event // the latest first
}

// OpenSession is a Session as its Owner sees it in the list.
type OpenSession struct {
	Session
	Address string // where it was opened; "" when opened before we kept it
	Current bool
}

// Event is an entry of the security log.
type Event struct {
	At      time.Time
	Kind    string
	Address string
}

// Change says who is changing their Account, and from where.
type Change struct {
	OwnerID owner.ID
	Session TokenHash // the one in use, which goes on
	Address string
	At      time.Time
}

// NewOffer is a new second factor offered to someone already signed in. It
// is a Challenge on setup, tied to the Session that asked for it: the first
// code of the new app activates it, within the same time.
func NewOffer(id owner.ID, session TokenHash, now time.Time) Challenge {
	return Challenge{tokenHash: session, ownerID: id, factor: NewSecondFactor(), setup: true, createdAt: now}
}

// ProfileRepository keeps what an Owner changes in their own Account. Each
// method that receives a SecondStep also spends its code and fails with
// ErrCodeInvalid, changing nothing, if that code does not work any more.
type ProfileRepository interface {
	FindProfile(ctx context.Context, id owner.ID) (Profile, error)
	FindSecondFactor(ctx context.Context, id owner.ID) (SecondFactor, error)
	// ConfirmPassword marks an Attempt made to confirm a change as a success.
	ConfirmPassword(ctx context.Context, attemptID int64) error
	// ChangePassword also ends every other Session, unfinished sign-in and
	// RecoveryLink. It returns ErrCredentials if a's password is no longer
	// the current one.
	ChangePassword(ctx context.Context, a Account, newHash string, by Change) error
	// SaveOffer replaces the Session's previous one.
	SaveOffer(ctx context.Context, attemptID int64, step SecondStep, offer Challenge) error
	// FindOffer returns ErrChallengeInvalid when the Session has none.
	FindOffer(ctx context.Context, id owner.ID, session TokenHash) (Challenge, error)
	// ReplaceSecondFactor spends the offer and ends every other Session. It
	// returns ErrChallengeInvalid if the offer was used by another request.
	ReplaceSecondFactor(ctx context.Context, attemptID int64, step SecondStep, by Change) error
	ReplaceRecoveryCodes(ctx context.Context, attemptID int64, step SecondStep, codes []TokenHash, by Change) error
	EndOtherSessions(ctx context.Context, by Change) error
	// Delete erases the Owner of the context with everything they have. It
	// cannot be undone.
	Delete(ctx context.Context, step SecondStep, e Email) error
}
