package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

type fakeAccounts struct {
	limits      map[owner.ID]int64
	unclaimed   owner.ID
	invitations map[account.TokenHash]account.Invitation
	accounts    map[string]account.Account
	recovery    map[account.TokenHash]account.RecoveryLink
	resets      []string
}

func (f *fakeAccounts) UnclaimedOwner(context.Context) (owner.ID, error) {
	if f.unclaimed == "" {
		return "", account.ErrNoExistingData
	}
	return f.unclaimed, nil
}

func (f *fakeAccounts) SaveInvitation(_ context.Context, inv account.Invitation) error {
	f.invitations[inv.TokenHash()] = inv
	return nil
}

func (f *fakeAccounts) FindInvitation(_ context.Context, h account.TokenHash) (account.Invitation, error) {
	inv, ok := f.invitations[h]
	if !ok {
		return account.Invitation{}, account.ErrInvitationInvalid
	}
	return inv, nil
}

func (f *fakeAccounts) Create(_ context.Context, a account.Account, spent account.TokenHash) error {
	delete(f.invitations, spent)
	f.accounts[a.Email().String()] = a
	return nil
}

func (f *fakeAccounts) FindByEmail(_ context.Context, e account.Email) (account.Account, error) {
	a, ok := f.accounts[e.String()]
	if !ok {
		return account.Account{}, account.ErrNotFound
	}
	return a, nil
}

func (f *fakeAccounts) FindByOwner(_ context.Context, id owner.ID) (account.Account, error) {
	for _, a := range f.accounts {
		if a.OwnerID() == id {
			return a, nil
		}
	}
	return account.Account{}, account.ErrNotFound
}

func (f *fakeAccounts) SetDisabled(_ context.Context, a account.Account) error {
	f.accounts[a.Email().String()] = a
	return nil
}

func (f *fakeAccounts) SaveRecoveryLink(_ context.Context, r account.RecoveryLink) error {
	f.recovery = map[account.TokenHash]account.RecoveryLink{r.TokenHash(): r}
	return nil
}

func (f *fakeAccounts) FindRecoveryLink(_ context.Context, h account.TokenHash) (account.RecoveryLink, error) {
	r, ok := f.recovery[h]
	if !ok {
		return account.RecoveryLink{}, account.ErrRecoveryInvalid
	}
	return r, nil
}

func (f *fakeAccounts) ResetPassword(_ context.Context, r account.RecoveryLink, hash, address string, _ time.Time) error {
	delete(f.recovery, r.TokenHash())
	f.resets = append(f.resets, r.Email().String()+" "+hash+" "+address)
	return nil
}

// fakeHasher counts the calls: hashing is expensive on purpose.
func (f *fakeAccounts) SetMonthlyLimit(_ context.Context, id owner.ID, microUSD int64) error {
	f.limits = map[owner.ID]int64{id: microUSD}
	return nil
}

type fakeHasher struct {
	calls, verified int
	during          func() // runs once, in the middle of a Verify
}

func (h *fakeHasher) Hash(_ context.Context, p string) (string, error) {
	h.calls++
	return "hashed:" + p, nil
}

func (h *fakeHasher) Verify(_ context.Context, p, hash string) (bool, error) {
	h.verified++
	if f := h.during; f != nil {
		h.during = nil
		f()
	}
	return hash == "hashed:"+p, nil
}

const goodPassword = "cavalo bateria grampo"

func newAccountFixture(now *time.Time) (*AccountService, *fakeAccounts, *fakeHasher) {
	repo := &fakeAccounts{invitations: map[account.TokenHash]account.Invitation{}, accounts: map[string]account.Account{}}
	h := &fakeHasher{}
	return NewAccountService(repo, h, func() time.Time { return *now }), repo, h
}

func TestAccountService_InviteAndAccept(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc, repo, _ := newAccountFixture(&now)
	repo.unclaimed = owner.NewID()
	ctx := context.Background()

	inv, err := svc.Invite(ctx, "Ada@example.com", true)
	if err != nil || inv.Token == "" || !inv.ExpiresAt.Equal(now.Add(48*time.Hour)) || inv.UnclaimedData {
		t.Fatalf("Invite = %+v, %v", inv, err)
	}
	a, err := svc.Accept(ctx, inv.Token, goodPassword)
	if err != nil || a.OwnerID() != repo.unclaimed || a.PasswordHash() != "hashed:"+goodPassword {
		t.Fatalf("Accept = %+v, %v; want the account of the existing data", a, err)
	}
	if _, err := svc.Accept(ctx, inv.Token, goodPassword); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("second use: error = %v, want ErrInvitationInvalid", err)
	}
}

func TestAccountService_InviteForSomeoneNew(t *testing.T) {
	now := time.Now()
	svc, repo, _ := newAccountFixture(&now)
	repo.unclaimed = owner.NewID()

	inv, err := svc.Invite(context.Background(), "bia@example.com", false)
	// The data left behind is reported: forgetting the option would give its
	// author an empty account.
	if err != nil || !inv.UnclaimedData {
		t.Fatalf("Invite = %+v, %v; want UnclaimedData", inv, err)
	}
	if a, err := svc.Accept(context.Background(), inv.Token, goodPassword); err != nil || a.OwnerID() == repo.unclaimed {
		t.Errorf("a new person must never receive the existing data: %v, %v", a.OwnerID(), err)
	}
}

func TestAccountService_InviteErrors(t *testing.T) {
	now := time.Now()
	svc, repo, _ := newAccountFixture(&now)
	if _, err := svc.Invite(context.Background(), "nope", false); !errors.Is(err, account.ErrInvalid) {
		t.Errorf("bad e-mail: %v", err)
	}
	if _, err := svc.Invite(context.Background(), "ada@example.com", true); !errors.Is(err, account.ErrNoExistingData) {
		t.Errorf("no data to receive: %v", err)
	}
	if len(repo.invitations) != 0 {
		t.Error("a refused invitation was saved")
	}
}

func TestAccountService_AcceptRefusesBeforeHashing(t *testing.T) {
	now := time.Now()
	svc, repo, hasher := newAccountFixture(&now)
	ctx := context.Background()
	inv, err := svc.Invite(ctx, "ada@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Accept(ctx, "guess", goodPassword); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("unknown token: %v", err)
	}
	if _, err := svc.Accept(ctx, inv.Token, "short"); !errors.Is(err, account.ErrPasswordShort) {
		t.Errorf("weak password: %v", err)
	}
	if len(repo.invitations) != 1 {
		t.Error("a refused password must not spend the invitation")
	}
	now = now.Add(48 * time.Hour)
	// Expired wins over the password: a dead link says nothing else.
	if _, err := svc.Accept(ctx, inv.Token, "short"); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("expired: %v", err)
	}
	if hasher.calls != 0 || len(repo.accounts) != 0 {
		t.Errorf("hashed %d times, %d accounts; want none", hasher.calls, len(repo.accounts))
	}
}

func TestAccountService_DisableAndEnable(t *testing.T) {
	now := time.Now()
	svc, repo, _ := newAccountFixture(&now)
	ctx := context.Background()
	inv, _ := svc.Invite(ctx, "ada@example.com", false)
	if _, err := svc.Accept(ctx, inv.Token, goodPassword); err != nil {
		t.Fatal(err)
	}
	if err := svc.Disable(ctx, " ADA@example.com"); err != nil || repo.accounts["ada@example.com"].Active() {
		t.Errorf("Disable: %v", err)
	}
	if err := svc.Enable(ctx, "ada@example.com"); err != nil || !repo.accounts["ada@example.com"].Active() {
		t.Errorf("Enable: %v", err)
	}
	if err := svc.Disable(ctx, "bia@example.com"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("unknown account: %v", err)
	}
}

// The invitation screen shows whose Account it will be.
func TestAccountService_InvitedEmail(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc, _, _ := newAccountFixture(&now)
	ctx := context.Background()
	inv, err := svc.Invite(ctx, "Ada@Example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.InvitedEmail(ctx, inv.Token); err != nil || got != "ada@example.com" {
		t.Errorf("InvitedEmail = %q, %v", got, err)
	}
	if _, err := svc.InvitedEmail(ctx, "guess"); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("unknown token: error = %v, want ErrInvitationInvalid", err)
	}
	now = inv.ExpiresAt
	if _, err := svc.InvitedEmail(ctx, inv.Token); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("expired: error = %v, want ErrInvitationInvalid", err)
	}
}

// slowHasher stays in Hash until released.
type slowHasher struct {
	fakeHasher
	started, release chan struct{}
}

func (h *slowHasher) Hash(ctx context.Context, p string) (string, error) {
	h.started <- struct{}{}
	<-h.release
	return h.fakeHasher.Hash(ctx, p)
}

// One invitation is worth one hash at a time: sending the same accept many
// times must not fill the queue everyone's sign-in goes through.
func TestAccountService_AcceptOneAtATime(t *testing.T) {
	now := time.Now()
	_, repo, _ := newAccountFixture(&now)
	h := &slowHasher{started: make(chan struct{}, 2), release: make(chan struct{})}
	svc := NewAccountService(repo, h, time.Now)
	ctx := context.Background()
	inv, err := svc.Invite(ctx, "ada@example.com", false)
	if err != nil {
		t.Fatal(err)
	}

	first := make(chan error, 1)
	go func() {
		_, err := svc.Accept(ctx, inv.Token, goodPassword)
		first <- err
	}()
	<-h.started
	second := make(chan error, 1)
	go func() {
		_, err := svc.Accept(ctx, inv.Token, goodPassword)
		second <- err
	}()
	select {
	case err := <-second:
		if !errors.Is(err, account.ErrBusy) {
			t.Errorf("second at the same time: error = %v, want ErrBusy", err)
		}
	case <-h.started:
		t.Error("the same invitation started a second hash")
	}
	close(h.release)
	if err := <-first; err != nil {
		t.Errorf("first: %v", err)
	}
	// The invitation is free again, and spent.
	if _, err := svc.Accept(ctx, inv.Token, goodPassword); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("afterwards: error = %v, want ErrInvitationInvalid", err)
	}
}

func TestAccountService_Recover(t *testing.T) {
	now := time.Now()
	svc, repo, hasher := newAccountFixture(&now)
	ctx := context.Background()
	if _, err := svc.Recover(ctx, "ada@example.com", false); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("without an account: %v", err)
	}
	inv, _ := svc.Invite(ctx, "ada@example.com", false)
	if _, err := svc.Accept(ctx, inv.Token, goodPassword); err != nil {
		t.Fatal(err)
	}
	link, err := svc.Recover(ctx, " Ada@example.com", true)
	if err != nil || !link.ExpiresAt.Equal(now.Add(time.Hour)) || !repo.recovery[account.HashToken(link.Token)].ResetsSecondFactor() {
		t.Fatalf("Recover = %+v, %v", link, err)
	}
	if email, err := svc.RecoveringEmail(ctx, link.Token); err != nil || email != "ada@example.com" {
		t.Errorf("RecoveringEmail = %q, %v", email, err)
	}
	before := hasher.calls
	if err := svc.ResetPassword(ctx, link.Token, "senha1234567", "203.0.113.7"); !errors.Is(err, account.ErrPasswordCommon) {
		t.Errorf("weak password: %v", err)
	}
	if err := svc.ResetPassword(ctx, "guess", goodPassword, "203.0.113.7"); !errors.Is(err, account.ErrRecoveryInvalid) || hasher.calls != before {
		t.Errorf("unknown link: %v, %d hashes", err, hasher.calls-before)
	}
	if err := svc.ResetPassword(ctx, link.Token, goodPassword, "203.0.113.7"); err != nil {
		t.Fatal(err)
	}
	if want := "ada@example.com hashed:" + goodPassword + " 203.0.113.7"; len(repo.resets) != 1 || repo.resets[0] != want {
		t.Errorf("resets = %v", repo.resets)
	}
	if err := svc.ResetPassword(ctx, link.Token, goodPassword, ""); !errors.Is(err, account.ErrRecoveryInvalid) {
		t.Errorf("the link worked twice: %v", err)
	}
}

func TestAccountService_ExpiredRecovery(t *testing.T) {
	now := time.Now()
	svc, _, _ := newAccountFixture(&now)
	ctx := context.Background()
	inv, _ := svc.Invite(ctx, "ada@example.com", false)
	if _, err := svc.Accept(ctx, inv.Token, goodPassword); err != nil {
		t.Fatal(err)
	}
	link, _ := svc.Recover(ctx, "ada@example.com", false)
	now = now.Add(time.Hour)
	if _, err := svc.RecoveringEmail(ctx, link.Token); !errors.Is(err, account.ErrRecoveryInvalid) {
		t.Errorf("RecoveringEmail: %v", err)
	}
	if err := svc.ResetPassword(ctx, link.Token, goodPassword, ""); !errors.Is(err, account.ErrRecoveryInvalid) {
		t.Errorf("ResetPassword: %v", err)
	}
}

func TestAccountService_SetMonthlyLimit(t *testing.T) {
	now := time.Now()
	svc, repo, _ := newAccountFixture(&now)
	ctx := context.Background()
	inv, _ := svc.Invite(ctx, "ada@example.com", false)
	if _, err := svc.Accept(ctx, inv.Token, "cavalo bateria grampo"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetMonthlyLimit(ctx, "Ada@example.com", "2,50"); err != nil || len(repo.limits) != 1 {
		t.Fatalf("limits = %v, %v", repo.limits, err)
	}
	for _, got := range repo.limits {
		if got != 2_500_000 {
			t.Errorf("limit = %d", got)
		}
	}
	if err := svc.SetMonthlyLimit(ctx, "bia@example.com", "1"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("no account: %v", err)
	}
	if err := svc.SetMonthlyLimit(ctx, "ada@example.com", "1.234"); err == nil {
		t.Error("ambiguous amount accepted")
	}
}
