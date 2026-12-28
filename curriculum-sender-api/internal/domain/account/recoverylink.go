package account

import (
	"errors"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// recoveryLife is shorter than an Invitation's: this link opens an Account
// that already has data.
const recoveryLife = time.Hour

var (
	// ErrRecoveryInvalid covers every reason, like ErrInvitationInvalid.
	ErrRecoveryInvalid = errors.New("the recovery link is not valid or has expired")
	// ErrDisabled: recovering must not be a way around disabling.
	ErrDisabled = errors.New("the account is disabled")
)

// RecoveryLink lets the person of an Account choose a new password, once and
// in time. Whoever runs the server creates it: the system sends no e-mail.
type RecoveryLink struct {
	tokenHash          TokenHash
	ownerID            owner.ID
	email              Email
	resetsSecondFactor bool
	createdAt          time.Time
	expiresAt          time.Time
}

// NewRecoveryLink returns the link and its token. resetSecondFactor also
// removes the second factor when the link is used, for who lost the app and
// the recovery codes; it is explicit because the link alone then opens the
// Account.
func NewRecoveryLink(a Account, resetSecondFactor bool, now time.Time) (RecoveryLink, string, error) {
	if !a.Active() {
		return RecoveryLink{}, "", ErrDisabled
	}
	token := newToken()
	return RestoreRecoveryLink(HashToken(token), a.OwnerID(), a.Email(), resetSecondFactor, now, now.Add(recoveryLife)), token, nil
}

// RestoreRecoveryLink rebuilds a stored one.
func RestoreRecoveryLink(hash TokenHash, id owner.ID, e Email, resetSecondFactor bool, createdAt, expiresAt time.Time) RecoveryLink {
	return RecoveryLink{tokenHash: hash, ownerID: id, email: e, resetsSecondFactor: resetSecondFactor, createdAt: createdAt, expiresAt: expiresAt}
}

func (r RecoveryLink) TokenHash() TokenHash     { return r.tokenHash }
func (r RecoveryLink) OwnerID() owner.ID        { return r.ownerID }
func (r RecoveryLink) Email() Email             { return r.email }
func (r RecoveryLink) ResetsSecondFactor() bool { return r.resetsSecondFactor }
func (r RecoveryLink) CreatedAt() time.Time     { return r.createdAt }
func (r RecoveryLink) ExpiresAt() time.Time     { return r.expiresAt }

// Check reports whether the link can still be used.
func (r RecoveryLink) Check(now time.Time) error {
	if !now.Before(r.expiresAt) {
		return ErrRecoveryInvalid
	}
	return nil
}
