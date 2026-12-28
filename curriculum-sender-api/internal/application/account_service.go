package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// AccountService creates Accounts by Invitation and turns them on and off.
type AccountService struct {
	repo   account.Repository
	hasher account.Hasher
	now    func() time.Time
	// accepting has the hash of each token being accepted right now. A
	// sync.Map is a map several requests can use at once.
	accepting sync.Map
}

func NewAccountService(repo account.Repository, hasher account.Hasher, now func() time.Time) *AccountService {
	return &AccountService{repo: repo, hasher: hasher, now: now}
}

// Invited is a new Invitation as whoever sends it needs to see it. Token is
// a secret and cannot be read again.
type Invited struct {
	Token     string
	ExpiresAt time.Time
	// UnclaimedData: there is data without an Account and this Invitation
	// does not give access to it.
	UnclaimedData bool
}

// Invite creates an Invitation. With existingData, the person receives the
// data saved before there were Accounts.
func (s *AccountService) Invite(ctx context.Context, email string, existingData bool) (Invited, error) {
	e, err := account.ParseEmail(email)
	if err != nil {
		return Invited{}, err
	}
	unclaimed, err := s.repo.UnclaimedOwner(ctx)
	if err != nil && (existingData || !errors.Is(err, account.ErrNoExistingData)) {
		return Invited{}, fmt.Errorf("finding the existing data: %w", err)
	}
	var target owner.ID
	if existingData {
		target = unclaimed
	}
	inv, token := account.NewInvitation(e, target, s.now())
	if err := s.repo.SaveInvitation(ctx, inv); err != nil {
		return Invited{}, fmt.Errorf("saving the invitation: %w", err)
	}
	return Invited{Token: token, ExpiresAt: inv.ExpiresAt(), UnclaimedData: !existingData && unclaimed != ""}, nil
}

// InvitedEmail says whose Account the token would create.
func (s *AccountService) InvitedEmail(ctx context.Context, token string) (string, error) {
	inv, err := s.invitation(ctx, account.HashToken(token))
	if err != nil {
		return "", err
	}
	return inv.Email().String(), nil
}

// invitation finds one that can still be accepted.
func (s *AccountService) invitation(ctx context.Context, hash account.TokenHash) (account.Invitation, error) {
	inv, err := s.repo.FindInvitation(ctx, hash)
	if err != nil {
		return account.Invitation{}, fmt.Errorf("finding the invitation: %w", err)
	}
	return inv, inv.Check(s.now())
}

// Accept creates the Account of whoever holds the token. The hash comes
// last: it is expensive, and only a valid Invitation may cause one, one at a
// time (account.ErrBusy): it is spent only at the end, so the same request
// sent many times would otherwise fill the queue everyone signs in through.
func (s *AccountService) Accept(ctx context.Context, token, password string) (account.Account, error) {
	hash := account.HashToken(token)
	if _, busy := s.accepting.LoadOrStore(hash, true); busy {
		return account.Account{}, account.ErrBusy
	}
	defer s.accepting.Delete(hash)
	inv, err := s.invitation(ctx, hash)
	if err != nil {
		return account.Account{}, err
	}
	if err := account.CheckPassword(password, inv.Email()); err != nil {
		return account.Account{}, err
	}
	passwordHash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return account.Account{}, fmt.Errorf("hashing the password: %w", err)
	}
	a, err := inv.Accept(passwordHash, s.now())
	if err != nil {
		return account.Account{}, err
	}
	if err := s.repo.Create(ctx, a, hash); err != nil {
		return account.Account{}, fmt.Errorf("creating the account: %w", err)
	}
	return a, nil
}

// Disable blocks an Account and keeps its data.
func (s *AccountService) Disable(ctx context.Context, email string) error {
	return s.change(ctx, email, func(a account.Account) account.Account { return a.Disable(s.now()) })
}

// Enable undoes Disable.
func (s *AccountService) Enable(ctx context.Context, email string) error {
	return s.change(ctx, email, account.Account.Enable)
}

func (s *AccountService) change(ctx context.Context, email string, fn func(account.Account) account.Account) error {
	e, err := account.ParseEmail(email)
	if err != nil {
		return err
	}
	a, err := s.repo.FindByEmail(ctx, e)
	if err != nil {
		return fmt.Errorf("finding the account: %w", err)
	}
	return s.repo.SetDisabled(ctx, fn(a))
}
