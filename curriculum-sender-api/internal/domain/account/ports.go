package account

import (
	"context"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// Hasher turns a password into what can be stored.
type Hasher interface {
	Hash(password string) (string, error)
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
	// SetDisabled stores whether the Account is disabled.
	SetDisabled(ctx context.Context, a Account) error
}
