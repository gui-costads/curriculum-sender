package account

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// invitationLife is how long an Invitation can be accepted.
const invitationLife = 48 * time.Hour

// ErrNoExistingData: there is no Owner waiting for an Account.
var ErrNoExistingData = errors.New("there is no data waiting for an account")

// ErrInvitationInvalid covers every reason (unknown, used, replaced or
// expired): telling them apart would help only who is guessing.
var ErrInvitationInvalid = errors.New("the invitation is not valid or has expired")

// TokenHash is what we store of a token. The token itself is only in the
// link: whoever reads the database cannot use a pending invitation.
type TokenHash [sha256.Size]byte

// HashToken hashes a token. A fast hash is right here: the token has 256
// random bits, so there is nothing to guess (unlike a password).
func HashToken(token string) TokenHash { return sha256.Sum256([]byte(token)) }

func newToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:]) // never returns an error (Go ≥ 1.24)
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// Invitation lets one person create their Account, once and in time.
type Invitation struct {
	tokenHash TokenHash
	email     Email
	ownerID   owner.ID // empty: accepting creates a new Owner
	createdAt time.Time
	expiresAt time.Time
}

// NewInvitation returns the Invitation and its token, which exists only in
// this return value. existing is the Owner whose data the person receives,
// or empty for someone new.
func NewInvitation(e Email, existing owner.ID, now time.Time) (Invitation, string) {
	token := newToken()
	return Invitation{tokenHash: HashToken(token), email: e, ownerID: existing, createdAt: now, expiresAt: now.Add(invitationLife)}, token
}

// RestoreInvitation rebuilds a stored Invitation; ownerID may be empty.
func RestoreInvitation(hash TokenHash, email, ownerID string, createdAt, expiresAt time.Time) (Invitation, error) {
	e, err := ParseEmail(email)
	if err != nil {
		return Invitation{}, err
	}
	inv := Invitation{tokenHash: hash, email: e, createdAt: createdAt, expiresAt: expiresAt}
	if ownerID != "" {
		if inv.ownerID, err = owner.ParseID(ownerID); err != nil {
			return Invitation{}, err
		}
	}
	return inv, nil
}

func (i Invitation) TokenHash() TokenHash { return i.tokenHash }
func (i Invitation) Email() Email         { return i.email }
func (i Invitation) OwnerID() owner.ID    { return i.ownerID }
func (i Invitation) CreatedAt() time.Time { return i.createdAt }
func (i Invitation) ExpiresAt() time.Time { return i.expiresAt }

// Check reports whether the Invitation can still be accepted.
func (i Invitation) Check(now time.Time) error {
	if !now.Before(i.expiresAt) {
		return ErrInvitationInvalid
	}
	return nil
}

// Accept creates the Account. It is the only way one is born.
func (i Invitation) Accept(passwordHash string, now time.Time) (Account, error) {
	if err := i.Check(now); err != nil {
		return Account{}, err
	}
	if passwordHash == "" {
		return Account{}, errors.New("an account needs a password hash")
	}
	id := i.ownerID
	if id == "" {
		id = owner.NewID()
	}
	return Account{ownerID: id, email: i.email, passwordHash: passwordHash, createdAt: now}, nil
}
