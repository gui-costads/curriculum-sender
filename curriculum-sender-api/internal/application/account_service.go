package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// AccountService creates Accounts by Invitation, turns them on and off and
// lets people back in with a RecoveryLink.
type AccountService struct {
	repo   account.Repository
	hasher account.Hasher
	now    func() time.Time
	// accepting has the hash of each link being used right now. A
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

// use lets one request at a time use a link (account.ErrBusy): it is spent
// only at the end, so the same request sent many times would otherwise fill
// the queue of hashes everyone signs in through. Call done at the end.
func (s *AccountService) use(link account.TokenHash) (done func(), err error) {
	if _, busy := s.accepting.LoadOrStore(link, true); busy {
		return nil, account.ErrBusy
	}
	return func() { s.accepting.Delete(link) }, nil
}

// hashNew checks and hashes a chosen password. It comes after the link was
// found valid: the hash is expensive, and nothing else may cause one.
func (s *AccountService) hashNew(ctx context.Context, password string, e account.Email) (string, error) {
	if err := account.CheckPassword(password, e); err != nil {
		return "", err
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return "", fmt.Errorf("hashing the password: %w", err)
	}
	return hash, nil
}

// Accept creates the Account of whoever holds the token.
func (s *AccountService) Accept(ctx context.Context, token, password string) (account.Account, error) {
	hash := account.HashToken(token)
	done, err := s.use(hash)
	if err != nil {
		return account.Account{}, err
	}
	defer done()
	inv, err := s.invitation(ctx, hash)
	if err != nil {
		return account.Account{}, err
	}
	passwordHash, err := s.hashNew(ctx, password, inv.Email())
	if err != nil {
		return account.Account{}, err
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

// SetMonthlyLimit changes how much the Account may spend with the LLM per
// month, given in dollars ("2.50").
func (s *AccountService) SetMonthlyLimit(ctx context.Context, email, dollars string) error {
	limit, err := usage.ParseLimit(dollars)
	if err != nil {
		return err
	}
	a, err := s.find(ctx, email)
	if err != nil {
		return err
	}
	return s.repo.SetMonthlyLimit(ctx, a.OwnerID(), limit)
}

func (s *AccountService) change(ctx context.Context, email string, fn func(account.Account) account.Account) error {
	a, err := s.find(ctx, email)
	if err != nil {
		return err
	}
	return s.repo.SetDisabled(ctx, fn(a))
}

func (s *AccountService) find(ctx context.Context, email string) (account.Account, error) {
	e, err := account.ParseEmail(email)
	if err != nil {
		return account.Account{}, err
	}
	a, err := s.repo.FindByEmail(ctx, e)
	if err != nil {
		return account.Account{}, fmt.Errorf("finding the account: %w", err)
	}
	return a, nil
}

// Recovering is a new RecoveryLink as whoever sends it needs to see it. Token
// is a secret and cannot be read again.
type Recovering struct {
	Token     string
	ExpiresAt time.Time
}

// Recover creates a RecoveryLink. Nothing changes in the Account until it is
// used, so a link made by mistake locks nobody out.
func (s *AccountService) Recover(ctx context.Context, email string, resetSecondFactor bool) (Recovering, error) {
	a, err := s.find(ctx, email)
	if err != nil {
		return Recovering{}, err
	}
	link, token, err := account.NewRecoveryLink(a, resetSecondFactor, s.now())
	if err != nil {
		return Recovering{}, err
	}
	if err := s.repo.SaveRecoveryLink(ctx, link); err != nil {
		return Recovering{}, fmt.Errorf("saving the recovery link: %w", err)
	}
	return Recovering{Token: token, ExpiresAt: link.ExpiresAt()}, nil
}

// RecoveringEmail says whose Account the token recovers.
func (s *AccountService) RecoveringEmail(ctx context.Context, token string) (string, error) {
	link, err := s.recoveryLink(ctx, account.HashToken(token))
	if err != nil {
		return "", err
	}
	return link.Email().String(), nil
}

func (s *AccountService) recoveryLink(ctx context.Context, hash account.TokenHash) (account.RecoveryLink, error) {
	link, err := s.repo.FindRecoveryLink(ctx, hash)
	if err != nil {
		return account.RecoveryLink{}, fmt.Errorf("finding the recovery link: %w", err)
	}
	return link, link.Check(s.now())
}

// ResetPassword gives a new password to the Account of whoever holds the
// token and signs it out everywhere. The second factor is still asked for,
// unless the link was made to remove it.
func (s *AccountService) ResetPassword(ctx context.Context, token, password, address string) error {
	hash := account.HashToken(token)
	done, err := s.use(hash)
	if err != nil {
		return err
	}
	defer done()
	link, err := s.recoveryLink(ctx, hash)
	if err != nil {
		return err
	}
	passwordHash, err := s.hashNew(ctx, password, link.Email())
	if err != nil {
		return err
	}
	if err := s.repo.ResetPassword(ctx, link, passwordHash, address, s.now()); err != nil {
		return fmt.Errorf("resetting the password: %w", err)
	}
	return nil
}
