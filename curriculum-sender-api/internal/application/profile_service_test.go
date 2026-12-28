package application

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// fakeProfiles writes down what was asked, in order.
type fakeProfiles struct {
	calls   []string
	profile account.Profile
	factor  account.SecondFactor
	offer   account.Challenge
	step    account.SecondStep
	codes   []account.TokenHash
	kept    account.TokenHash
	newHash string
	err     error
}

func (f *fakeProfiles) did(what string) error { f.calls = append(f.calls, what); return f.err }

func (f *fakeProfiles) FindProfile(context.Context, owner.ID) (account.Profile, error) {
	return f.profile, f.err
}
func (f *fakeProfiles) ConfirmPassword(context.Context, int64) error { return f.did("confirmed") }
func (f *fakeProfiles) FindSecondFactor(context.Context, owner.ID) (account.SecondFactor, error) {
	return f.factor, nil
}
func (f *fakeProfiles) ChangePassword(_ context.Context, _ account.Account, newHash string, by account.Change) error {
	f.newHash, f.kept = newHash, by.Session
	return f.did("password")
}
func (f *fakeProfiles) SaveOffer(_ context.Context, _ int64, step account.SecondStep, offer account.Challenge) error {
	f.step, f.offer = step, offer
	return f.did("offer")
}
func (f *fakeProfiles) FindOffer(_ context.Context, id owner.ID, session account.TokenHash) (account.Challenge, error) {
	if f.offer.TokenHash() != session || f.offer.OwnerID() != id {
		return account.Challenge{}, account.ErrChallengeInvalid
	}
	return f.offer, nil
}
func (f *fakeProfiles) ReplaceSecondFactor(_ context.Context, _ int64, step account.SecondStep, by account.Change) error {
	f.step, f.kept = step, by.Session
	return f.did("replaced")
}
func (f *fakeProfiles) ReplaceRecoveryCodes(_ context.Context, _ int64, _ account.SecondStep, codes []account.TokenHash, _ account.Change) error {
	f.codes = codes
	return f.did("codes")
}
func (f *fakeProfiles) EndOtherSessions(_ context.Context, by account.Change) error {
	f.kept = by.Session
	return f.did("ended")
}
func (f *fakeProfiles) Delete(_ context.Context, step account.SecondStep, _ account.Email) error {
	f.step = step
	return f.did("deleted")
}

type profileFixture struct {
	svc      *ProfileService
	repo     *fakeProfiles
	sessions *fakeSessions
	hasher   *fakeHasher
	ctx      context.Context // Ada's
	me       Me
	now      time.Time
}

func newProfileFixture(t *testing.T) *profileFixture {
	t.Helper()
	f := &profileFixture{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC), me: Me{Token: "TOKEN", Address: "203.0.113.7"}}
	_, sessions, accounts, hasher := newSessionFixture(t, &f.now)
	f.sessions, f.hasher = sessions, hasher
	f.repo = &fakeProfiles{factor: account.NewSecondFactor()}
	f.ctx = owner.NewContext(context.Background(), accounts.accounts["ada@example.com"].OwnerID())
	f.svc = NewProfileService(accounts, sessions, f.repo, hasher, drawFake, func() time.Time { return f.now })
	return f
}

func (f *profileFixture) right(t *testing.T) Confirmation {
	return Confirmation{Password: goodPassword, Code: appCode(t, f.repo.factor.Key(), f.now)}
}

func TestProfile_ChangePassword(t *testing.T) {
	f := newProfileFixture(t)
	const next = "girafa telhado violino"
	if err := f.svc.ChangePassword(f.ctx, f.me, "wrong password here", next); !errors.Is(err, account.ErrCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	if err := f.svc.ChangePassword(f.ctx, f.me, goodPassword, "123"); !errors.Is(err, account.ErrPasswordShort) {
		t.Errorf("weak new password: %v", err)
	}
	if len(f.repo.calls) != 0 || len(f.sessions.attempts) != 1 {
		t.Fatalf("calls %v, attempts %d; want none and 1 (a weak new password is not a guess)", f.repo.calls, len(f.sessions.attempts))
	}
	if err := f.svc.ChangePassword(f.ctx, f.me, goodPassword, next); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.repo.calls, []string{"confirmed", "password"}) || f.repo.newHash != "hashed:"+next || f.repo.kept != account.HashToken("TOKEN") {
		t.Errorf("calls %v, hash %q", f.repo.calls, f.repo.newHash)
	}
	if a := f.sessions.attempts[1]; a.Address != f.me.Address || a.OwnerID == "" {
		t.Errorf("attempt = %+v", a) // counted with the sign-in's own mistakes
	}
}

// The sensitive actions, each needing the password and the code.
func (f *profileFixture) sensitive() map[string]func(Confirmation) error {
	return map[string]func(Confirmation) error{
		"offer":   func(c Confirmation) error { _, err := f.svc.OfferSecondFactor(f.ctx, f.me, c); return err },
		"codes":   func(c Confirmation) error { _, err := f.svc.NewRecoveryCodes(f.ctx, f.me, c); return err },
		"deleted": func(c Confirmation) error { return f.svc.Delete(f.ctx, f.me, c) },
	}
}

func TestProfile_SensitiveActionsNeedBoth(t *testing.T) {
	for _, name := range []string{"offer", "codes", "deleted"} {
		f := newProfileFixture(t)
		do, right := f.sensitive()[name], f.right(t)
		if err := do(Confirmation{Password: "wrong", Code: right.Code}); !errors.Is(err, account.ErrCredentials) || f.sessions.codeAttempts != 0 {
			t.Errorf("%s, wrong password: %v (%d codes tried)", name, err, f.sessions.codeAttempts)
		}
		if err := do(Confirmation{Password: goodPassword, Code: "000000"}); !errors.Is(err, account.ErrCodeInvalid) {
			t.Errorf("%s, wrong code: %v", name, err)
		}
		if slices.Contains(f.repo.calls, name) {
			t.Fatalf("%s was done anyway: %v", name, f.repo.calls)
		}
		var wait *account.TooManyAttemptsError
		many := account.Failures{Count: 30, Last: f.now}
		f.sessions.beforeCode = many
		if err := do(right); !errors.As(err, &wait) {
			t.Errorf("%s, too many codes: %v", name, err)
		}
		f.sessions.beforeCode, f.sessions.before = account.Failures{}, many
		if err := do(right); !errors.As(err, &wait) {
			t.Errorf("%s, too many passwords: %v", name, err)
		}
		f.sessions.before = account.Failures{}
		if err := do(right); err != nil || !slices.Contains(f.repo.calls, name) {
			t.Errorf("%s, all right: %v, %v", name, err, f.repo.calls)
		}
	}
}

// A recovery code stands for the app (a lost phone); the repository spends it.
func TestProfile_RecoveryCodeInsteadOfTheApp(t *testing.T) {
	f := newProfileFixture(t)
	if err := f.svc.Delete(f.ctx, f.me, Confirmation{Password: goodPassword, Code: "ABCD-EFGH-IJKL-MNOP"}); err != nil || f.repo.step.SpentCode == nil {
		t.Errorf("%v, step %+v", err, f.repo.step)
	}
}

func TestProfile_ChangeSecondFactor(t *testing.T) {
	f := newProfileFixture(t)
	if _, err := f.svc.ActivateSecondFactor(f.ctx, f.me, "123456"); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("nothing offered: %v", err)
	}
	setup, err := f.svc.OfferSecondFactor(f.ctx, f.me, f.right(t))
	if err != nil || setup.Key == f.repo.factor.Key() || setup.QR.Path != "drawn" {
		t.Fatalf("setup = %+v, %v", setup, err)
	}
	if _, err := f.svc.ActivateSecondFactor(f.ctx, Me{Token: "ANOTHER"}, appCode(t, setup.Key, f.now)); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("from another session: %v", err)
	}
	if _, err := f.svc.ActivateSecondFactor(f.ctx, f.me, "000000"); !errors.Is(err, account.ErrCodeInvalid) {
		t.Errorf("wrong code: %v", err)
	}
	// Someone with a stolen session has not seen the key: guesses count.
	var wait *account.TooManyAttemptsError
	f.sessions.beforeCode = account.Failures{Count: 30, Last: f.now}
	if _, err := f.svc.ActivateSecondFactor(f.ctx, f.me, appCode(t, setup.Key, f.now)); !errors.As(err, &wait) {
		t.Errorf("too many codes: %v", err)
	}
	f.sessions.beforeCode = account.Failures{}
	codes, err := f.svc.ActivateSecondFactor(f.ctx, f.me, appCode(t, setup.Key, f.now))
	if err != nil || len(codes) != 10 || len(f.repo.step.NewCodes) != 10 || f.repo.step.Factor.Key() != setup.Key || f.repo.kept != account.HashToken("TOKEN") {
		t.Errorf("codes %v, %v", codes, err)
	}
	f.now = f.now.Add(account.ChallengeLife)
	if _, err := f.svc.ActivateSecondFactor(f.ctx, f.me, appCode(t, setup.Key, f.now)); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("too late: %v", err)
	}
}

func TestProfile_NewRecoveryCodes(t *testing.T) {
	f := newProfileFixture(t)
	codes, err := f.svc.NewRecoveryCodes(f.ctx, f.me, f.right(t))
	if err != nil || len(codes) != 10 || len(f.repo.codes) != 10 {
		t.Errorf("codes = %v, %v", codes, err)
	}
}

func TestProfile_Get(t *testing.T) {
	f := newProfileFixture(t)
	id, _ := owner.FromContext(f.ctx)
	open := func(token string, used time.Time) account.OpenSession {
		return account.OpenSession{Session: account.RestoreSession(account.HashToken(token), id, used, used)}
	}
	f.repo.profile.Sessions = []account.OpenSession{open("TOKEN", f.now), open("OTHER", f.now), open("OLD", f.now.AddDate(0, 0, -8))}
	p, err := f.svc.Get(f.ctx, f.me)
	if err != nil || len(p.Sessions) != 2 || !p.Sessions[0].Current || p.Sessions[1].Current {
		t.Errorf("sessions = %+v, %v; want the two that still work, the first being this one", p.Sessions, err)
	}
	if err := f.svc.EndOtherSessions(f.ctx, f.me); err != nil || f.repo.kept != account.HashToken("TOKEN") {
		t.Errorf("ending: %v", err)
	}
}

func TestProfile_WithoutOwnerRefuses(t *testing.T) {
	f := newProfileFixture(t)
	c := f.right(t)
	f.ctx = context.Background()
	for name, do := range f.sensitive() {
		if err := do(c); !errors.Is(err, owner.ErrMissing) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, get := f.svc.Get(f.ctx, f.me)
	_, activate := f.svc.ActivateSecondFactor(f.ctx, f.me, "1")
	for _, err := range []error{get, activate, f.svc.EndOtherSessions(f.ctx, f.me), f.svc.ChangePassword(f.ctx, f.me, goodPassword, "girafa telhado violino")} {
		if !errors.Is(err, owner.ErrMissing) {
			t.Errorf("without an Owner: %v", err)
		}
	}
	if len(f.repo.calls) != 0 {
		t.Errorf("calls = %v", f.repo.calls)
	}
}

// See TestSessionService_OnePasswordAtATime.
func TestProfile_OnePasswordAtATime(t *testing.T) {
	f := newProfileFixture(t)
	c := f.right(t)
	var change, erase error
	again := func() {
		change = f.svc.ChangePassword(f.ctx, f.me, goodPassword, "girafa telhado violino")
		erase = f.svc.Delete(f.ctx, f.me, c)
	}
	f.hasher.during = again
	if err := f.svc.ChangePassword(f.ctx, f.me, goodPassword, "girafa telhado violino"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(change, account.ErrBusy) || !errors.Is(erase, account.ErrBusy) {
		t.Errorf("during a change: %v, %v", change, erase)
	}
	f.hasher.during = again
	if _, err := f.svc.NewRecoveryCodes(f.ctx, f.me, c); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(change, account.ErrBusy) || !errors.Is(erase, account.ErrBusy) {
		t.Errorf("during a confirmation: %v, %v", change, erase)
	}
}
