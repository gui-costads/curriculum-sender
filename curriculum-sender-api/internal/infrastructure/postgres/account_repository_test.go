//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

var invitedAt = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func invite(t *testing.T, repo *AccountRepository, email string, id owner.ID, at time.Time) account.Invitation {
	t.Helper()
	e, err := account.ParseEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := account.NewInvitation(e, id, at)
	if err := repo.SaveInvitation(context.Background(), inv); err != nil {
		t.Fatalf("SaveInvitation(%s): %v", email, err)
	}
	return inv
}

func accept(t *testing.T, inv account.Invitation) account.Account {
	t.Helper()
	a, err := inv.Accept("hash", invitedAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func rowCount(t *testing.T, db *pgxpool.Pool, table string) (n int) {
	t.Helper()
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAccountRepository_InvitationBecomesAccount(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewAccountRepository(db), context.Background()
	inv := invite(t, repo, "ada@example.com", testOwner, invitedAt)

	got, err := repo.FindInvitation(ctx, inv.TokenHash())
	if err != nil || got.Email() != inv.Email() || got.OwnerID() != testOwner || !got.ExpiresAt().Equal(inv.ExpiresAt()) {
		t.Fatalf("FindInvitation = %+v, %v", got, err)
	}
	a := accept(t, got)
	if err := repo.Create(ctx, a, inv.TokenHash()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	saved, err := repo.FindByEmail(ctx, inv.Email())
	if err != nil || saved.OwnerID() != testOwner || saved.PasswordHash() != "hash" || !saved.Active() || !saved.CreatedAt().Equal(a.CreatedAt()) {
		t.Errorf("FindByEmail = %+v, %v", saved, err)
	}
	if _, err := repo.FindInvitation(ctx, inv.TokenHash()); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("spent invitation: error = %v", err)
	}
	if err := repo.Create(ctx, a, inv.TokenHash()); !errors.Is(err, account.ErrInvitationInvalid) {
		t.Errorf("spending twice: error = %v", err)
	}
}

func TestAccountRepository_NewPersonGetsANewOwner(t *testing.T) {
	db := newTestDB(t)
	repo := NewAccountRepository(db)
	inv := invite(t, repo, "bia@example.com", "", invitedAt)
	a := accept(t, inv)
	if err := repo.Create(context.Background(), a, inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, db, "owners"); n != 3 {
		t.Errorf("%d owners, want the two of the test plus one", n)
	}
}

// Ten people open the same link at once: one account, one Owner.
func TestAccountRepository_OneInvitationOneAccount(t *testing.T) {
	db := newTestDB(t)
	repo := NewAccountRepository(db)
	inv := invite(t, repo, "bia@example.com", "", invitedAt)
	results := make(chan error, 10)
	for range 10 {
		a := accept(t, inv)
		go func() { results <- repo.Create(context.Background(), a, inv.TokenHash()) }()
	}
	created := 0
	for range 10 {
		if err := <-results; err == nil {
			created++
		} else if !errors.Is(err, account.ErrInvitationInvalid) {
			t.Errorf("error = %v, want ErrInvitationInvalid", err)
		}
	}
	if created != 1 || rowCount(t, db, "accounts") != 1 || rowCount(t, db, "owners") != 3 {
		t.Errorf("created %d, %d accounts, %d owners", created, rowCount(t, db, "accounts"), rowCount(t, db, "owners"))
	}
}

func TestAccountRepository_NewInvitationReplacesThePendingOne(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewAccountRepository(db), context.Background()
	old := invite(t, repo, "ada@example.com", "", invitedAt)
	expired := invite(t, repo, "caio@example.com", "", invitedAt.Add(-72*time.Hour))
	forData := invite(t, repo, "wrong@example.com", testOwner, invitedAt)
	invite(t, repo, "ada@example.com", testOwner, invitedAt)

	for name, inv := range map[string]account.Invitation{"same e-mail": old, "same data": forData, "expired": expired} {
		if _, err := repo.FindInvitation(ctx, inv.TokenHash()); !errors.Is(err, account.ErrInvitationInvalid) {
			t.Errorf("%s: the old link still works (%v)", name, err)
		}
	}
	if n := rowCount(t, db, "invitations"); n != 1 {
		t.Errorf("%d invitations, want 1", n)
	}
}

func TestAccountRepository_EmailTaken(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewAccountRepository(db), context.Background()
	inv := invite(t, repo, "ada@example.com", testOwner, invitedAt)
	if err := repo.Create(ctx, accept(t, inv), inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	again, _ := account.NewInvitation(inv.Email(), "", invitedAt)
	if err := repo.SaveInvitation(ctx, again); !errors.Is(err, account.ErrEmailTaken) {
		t.Errorf("error = %v, want ErrEmailTaken", err)
	}
}

func TestAccountRepository_UnclaimedOwner(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewAccountRepository(db), context.Background()
	if _, err := repo.UnclaimedOwner(ctx); !errors.Is(err, ErrSeveralOwners) {
		t.Errorf("two candidates: error = %v, want ErrSeveralOwners", err)
	}
	inv := invite(t, repo, "ada@example.com", testOwner, invitedAt)
	if err := repo.Create(ctx, accept(t, inv), inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	if id, err := repo.UnclaimedOwner(ctx); err != nil || id != otherOwner {
		t.Errorf("= %v, %v; want the one without an account", id, err)
	}
	inv = invite(t, repo, "bia@example.com", otherOwner, invitedAt)
	if err := repo.Create(ctx, accept(t, inv), inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UnclaimedOwner(ctx); !errors.Is(err, account.ErrNoExistingData) {
		t.Errorf("none left: error = %v, want ErrNoExistingData", err)
	}
}

func TestAccountRepository_SetDisabled(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewAccountRepository(db), context.Background()
	inv := invite(t, repo, "ada@example.com", testOwner, invitedAt)
	a := accept(t, inv)
	if err := repo.SetDisabled(ctx, a.Disable(invitedAt)); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("account that does not exist: %v", err)
	}
	if err := repo.Create(ctx, a, inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetDisabled(ctx, a.Disable(invitedAt)); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.FindByEmail(ctx, a.Email()); !got.DisabledAt().Equal(invitedAt) {
		t.Errorf("DisabledAt = %v", got.DisabledAt())
	}
	if err := repo.SetDisabled(ctx, a.Enable()); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.FindByEmail(ctx, a.Email()); !got.Active() {
		t.Error("the account must be active again")
	}
}
