package application

import (
	"context"
	"fmt"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// ProfileService is what people do with their own Account. The Owner always
// comes from the context, so nobody can name someone else's.
type ProfileService struct {
	accounts account.Repository
	attempts account.SessionRepository
	profiles account.ProfileRepository
	hasher   account.Hasher
	draw     DrawQR
	now      func() time.Time
	checking turns
}

func NewProfileService(accounts account.Repository, attempts account.SessionRepository, profiles account.ProfileRepository, hasher account.Hasher, draw DrawQR, now func() time.Time) *ProfileService {
	return &ProfileService{accounts: accounts, attempts: attempts, profiles: profiles, hasher: hasher, draw: draw, now: now}
}

// Me is the request someone makes about themself.
type Me struct {
	Token   string // the session's, from the cookie
	Address string
}

// Confirmation proves again who is asking: an open session, or a session and
// the password, are not enough for the changes that lock someone out.
type Confirmation struct {
	Password string
	Code     string // of the app, or a recovery code
}

func (s *ProfileService) change(ctx context.Context, me Me) (account.Change, error) {
	id, err := owner.FromContext(ctx)
	if err != nil {
		return account.Change{}, err
	}
	return account.Change{OwnerID: id, Session: account.HashToken(me.Token), Address: me.Address, At: s.now()}, nil
}

// Get returns the Profile with the Sessions that still work.
func (s *ProfileService) Get(ctx context.Context, me Me) (account.Profile, error) {
	by, err := s.change(ctx, me)
	if err != nil {
		return account.Profile{}, err
	}
	p, err := s.profiles.FindProfile(ctx, by.OwnerID)
	if err != nil {
		return account.Profile{}, fmt.Errorf("reading the account: %w", err)
	}
	var open []account.OpenSession
	for _, o := range p.Sessions {
		if o.Check(by.At) == nil {
			o.Current = o.TokenHash() == by.Session
			open = append(open, o)
		}
	}
	p.Sessions = open
	return p, nil
}

// checkPassword counts mistakes together with the sign-in's: an open session
// is not a second place to guess the password.
func (s *ProfileService) checkPassword(ctx context.Context, by account.Change, password string) (account.Account, error) {
	a, err := s.accounts.FindByOwner(ctx, by.OwnerID)
	if err != nil {
		return account.Account{}, fmt.Errorf("finding the account: %w", err)
	}
	attempt, err := s.attempts.BeginAttempt(ctx, account.NewAttempt(a.Email(), a.OwnerID(), by.Address, by.At),
		func(person, address, network account.Failures) error {
			return account.CheckAttempt(person, address, network, by.At)
		})
	if err != nil {
		return account.Account{}, err
	}
	ok, err := s.hasher.Verify(ctx, password, a.PasswordHash())
	if err != nil {
		return account.Account{}, fmt.Errorf("checking the password: %w", err)
	}
	if !ok {
		return account.Account{}, account.ErrCredentials
	}
	if err := s.profiles.ConfirmPassword(ctx, attempt); err != nil {
		return account.Account{}, fmt.Errorf("recording the confirmation: %w", err)
	}
	return a, nil
}

// confirmed is what a right Confirmation leaves for the change to store.
type confirmed struct {
	account account.Account
	attempt int64
	step    account.SecondStep
}

func (s *ProfileService) confirm(ctx context.Context, by account.Change, c Confirmation) (confirmed, error) {
	done, err := s.checking.take(by.OwnerID)
	if err != nil {
		return confirmed{}, err
	}
	defer done()
	a, err := s.checkPassword(ctx, by, c.Password)
	if err != nil {
		return confirmed{}, err
	}
	attempt, err := s.beginCode(ctx, by)
	if err != nil {
		return confirmed{}, err
	}
	factor, err := s.profiles.FindSecondFactor(ctx, by.OwnerID)
	if err != nil {
		return confirmed{}, fmt.Errorf("finding the second factor: %w", err)
	}
	step, err := factor.Answer(c.Code, by.At)
	return confirmed{a, attempt, step}, err
}

func (s *ProfileService) beginCode(ctx context.Context, by account.Change) (int64, error) {
	return s.attempts.BeginCode(ctx, by.OwnerID, by.Address, by.At,
		func(f account.Failures) error { return account.CheckCodeAttempt(f, by.At) })
}

// ChangePassword keeps this Session and ends the others.
func (s *ProfileService) ChangePassword(ctx context.Context, me Me, password, newPassword string) error {
	by, err := s.change(ctx, me)
	if err != nil {
		return err
	}
	done, err := s.checking.take(by.OwnerID)
	if err != nil {
		return err
	}
	defer done()
	a, err := s.accounts.FindByOwner(ctx, by.OwnerID)
	if err != nil {
		return fmt.Errorf("finding the account: %w", err)
	}
	// Cheap, and says nothing about the current one: before the slow check.
	if err := account.CheckPassword(newPassword, a.Email()); err != nil {
		return err
	}
	if a, err = s.checkPassword(ctx, by, password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, newPassword)
	if err != nil {
		return fmt.Errorf("hashing the password: %w", err)
	}
	return s.profiles.ChangePassword(ctx, a, hash, by)
}

// OfferSecondFactor starts changing the authenticator app. The current one
// goes on working until ActivateSecondFactor, so giving up locks nobody out.
func (s *ProfileService) OfferSecondFactor(ctx context.Context, me Me, c Confirmation) (SecondFactorSetup, error) {
	by, err := s.change(ctx, me)
	if err != nil {
		return SecondFactorSetup{}, err
	}
	ok, err := s.confirm(ctx, by, c)
	if err != nil {
		return SecondFactorSetup{}, err
	}
	offer := account.NewOffer(by.OwnerID, by.Session, by.At)
	qr, err := s.draw(offer.Factor().URI(ok.account.Email()))
	if err != nil {
		return SecondFactorSetup{}, fmt.Errorf("drawing the QR code: %w", err)
	}
	if err := s.profiles.SaveOffer(ctx, ok.attempt, ok.step, offer); err != nil {
		return SecondFactorSetup{}, err
	}
	return SecondFactorSetup{Key: offer.Factor().Key(), QR: qr}, nil
}

// ActivateSecondFactor takes the first code of the new app and returns new
// recovery codes. Wrong codes count like any other: someone with a stolen
// session could be guessing while the person changes the app.
func (s *ProfileService) ActivateSecondFactor(ctx context.Context, me Me, code string) ([]string, error) {
	by, err := s.change(ctx, me)
	if err != nil {
		return nil, err
	}
	offer, err := s.profiles.FindOffer(ctx, by.OwnerID, by.Session)
	if err != nil {
		return nil, err
	}
	attempt, err := s.beginCode(ctx, by)
	if err != nil {
		return nil, err
	}
	step, codes, err := offer.Answer(code, by.At)
	if err != nil {
		return nil, err
	}
	if err := s.profiles.ReplaceSecondFactor(ctx, attempt, step, by); err != nil {
		return nil, err
	}
	return codes, nil
}

// NewRecoveryCodes replaces the ones there were.
func (s *ProfileService) NewRecoveryCodes(ctx context.Context, me Me, c Confirmation) ([]string, error) {
	by, err := s.change(ctx, me)
	if err != nil {
		return nil, err
	}
	ok, err := s.confirm(ctx, by, c)
	if err != nil {
		return nil, err
	}
	codes, hashes := account.NewRecoveryCodes()
	if err := s.profiles.ReplaceRecoveryCodes(ctx, ok.attempt, ok.step, hashes, by); err != nil {
		return nil, err
	}
	return codes, nil
}

// EndOtherSessions signs out everywhere else. It asks for nothing: it only
// takes access away, and may be urgent.
func (s *ProfileService) EndOtherSessions(ctx context.Context, me Me) error {
	by, err := s.change(ctx, me)
	if err != nil {
		return err
	}
	return s.profiles.EndOtherSessions(ctx, by)
}

// Delete erases the Account and all its data. It cannot be undone.
func (s *ProfileService) Delete(ctx context.Context, me Me, c Confirmation) error {
	by, err := s.change(ctx, me)
	if err != nil {
		return err
	}
	ok, err := s.confirm(ctx, by, c)
	if err != nil {
		return err
	}
	return s.profiles.Delete(ctx, ok.step, ok.account.Email())
}
