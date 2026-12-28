// Package account is how an Owner gets into the system: the Account, its
// password rules and the Invitation that creates it. The rest of the domain
// knows Owners only, never e-mails or passwords.
package account

import (
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

var (
	// ErrInvalid is the parent of every broken rule about what was typed.
	ErrInvalid = errors.New("invalid account data")

	ErrEmailInvalid = domainerr.New(ErrInvalid, "the e-mail is not valid")
	ErrNotFound     = errors.New("account not found")
	ErrEmailTaken   = errors.New("this e-mail already has an account")
	// ErrBusy: too many passwords are being checked; trying again soon works.
	ErrBusy = errors.New("too busy to check a password now")
)

const maxEmail = 254 // the longest address SMTP can carry

// Email is an address in the one form we store and compare: lower case.
type Email struct{ value string }

func ParseEmail(s string) (Email, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	// ParseAddress also accepts "Name <a@b>" and quoted names; requiring the
	// address to be the whole text, without quotes or spaces, leaves those out.
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || len(s) > maxEmail || strings.ContainsAny(s, "\" \t\r\n") {
		return Email{}, ErrEmailInvalid
	}
	return Email{s}, nil
}

func (e Email) String() string { return e.value }

// localPart is what comes before the @.
func (e Email) localPart() string {
	name, _, _ := strings.Cut(e.value, "@")
	return name
}

// Account is an Owner's access. Each Owner has at most one, so the Owner's
// ID identifies it. Its fields are private: an Account is born only from an
// accepted Invitation (or restored from the database).
type Account struct {
	ownerID      owner.ID
	email        Email
	passwordHash string
	createdAt    time.Time
	disabledAt   time.Time // zero while active
}

// Restore rebuilds a stored Account.
func Restore(ownerID, email, passwordHash string, createdAt, disabledAt time.Time) (Account, error) {
	id, err := owner.ParseID(ownerID)
	if err != nil {
		return Account{}, err
	}
	e, err := ParseEmail(email)
	if err != nil {
		return Account{}, err
	}
	return Account{ownerID: id, email: e, passwordHash: passwordHash, createdAt: createdAt, disabledAt: disabledAt}, nil
}

func (a Account) OwnerID() owner.ID     { return a.ownerID }
func (a Account) Email() Email          { return a.email }
func (a Account) PasswordHash() string  { return a.passwordHash }
func (a Account) CreatedAt() time.Time  { return a.createdAt }
func (a Account) DisabledAt() time.Time { return a.disabledAt }
func (a Account) Active() bool          { return a.disabledAt.IsZero() }

// Disable blocks the access and keeps the data. The first date stays.
func (a Account) Disable(now time.Time) Account {
	if a.Active() {
		a.disabledAt = now
	}
	return a
}

func (a Account) Enable() Account {
	a.disabledAt = time.Time{}
	return a
}
