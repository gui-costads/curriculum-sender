//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

const home = "203.0.113.7"

func newSessionRepo(t *testing.T) (*pgxpool.Pool, *SessionRepository, account.Account) {
	t.Helper()
	db := newTestDB(t)
	accounts := NewAccountRepository(db)
	inv := invite(t, accounts, "ada@example.com", testOwner, invitedAt)
	a := accept(t, inv)
	if err := accounts.Create(context.Background(), a, inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	return db, NewSessionRepository(db), a
}

func attempt(a account.Account, address string, at time.Time) account.Attempt {
	return account.NewAttempt(a.Email(), a.OwnerID(), address, at)
}

// counts runs BeginAttempt and returns the failures it saw before it.
func counts(t *testing.T, r *SessionRepository, a account.Attempt) (id int64, person, address account.Failures) {
	t.Helper()
	id, err := r.BeginAttempt(context.Background(), a, func(p, ad account.Failures) error {
		person, address = p, ad
		return nil
	})
	if err != nil {
		t.Fatalf("BeginAttempt: %v", err)
	}
	return id, person, address
}

func TestSessionRepository_SignInAndOut(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	ctx, at := context.Background(), invitedAt
	id, _, _ := counts(t, repo, attempt(a, home, at))
	s, _ := account.NewSession(a.OwnerID(), at)
	if err := repo.SignIn(ctx, id, s, account.TokenHash{}); err != nil {
		t.Fatal(err)
	}
	got, email, err := repo.FindSession(ctx, s.TokenHash())
	if err != nil || got.OwnerID() != testOwner || email != a.Email() || !got.CreatedAt().Equal(at) {
		t.Fatalf("FindSession = %+v, %v, %v", got, email, err)
	}
	if err := repo.TouchSession(ctx, s.TokenHash(), at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := repo.FindSession(ctx, s.TokenHash()); !got.LastUsedAt().Equal(at.Add(time.Hour)) {
		t.Errorf("LastUsedAt = %v", got.LastUsedAt())
	}
	if err := repo.SignOut(ctx, s.TokenHash(), home, at); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.FindSession(ctx, s.TokenHash()); !errors.Is(err, account.ErrSessionInvalid) {
		t.Errorf("after signing out: %v", err)
	}
	if err := repo.SignOut(ctx, s.TokenHash(), home, at); err != nil {
		t.Errorf("signing out twice: %v", err)
	}
	var kinds string
	if err := db.QueryRow(ctx, `SELECT string_agg(kind, ',' ORDER BY id) FROM security_events WHERE owner_id = $1`, string(testOwner)).Scan(&kinds); err != nil || kinds != "signed_in,signed_out" {
		t.Errorf("events = %q, %v", kinds, err)
	}
}

func TestSessionRepository_CountsFailures(t *testing.T) {
	_, repo, a := newSessionRepo(t)
	at := invitedAt
	for i := range 3 {
		counts(t, repo, attempt(a, home, at.Add(time.Duration(i)*time.Second)))
	}
	other := account.NewAttempt(mustEmail(t, "bia@example.com"), "", home, at.Add(time.Minute))
	if _, person, address := counts(t, repo, other); person.Count != 0 || address.Count != 3 || !address.Last.Equal(at.Add(2*time.Second)) {
		t.Errorf("another e-mail: person %+v, address %+v", person, address)
	}
	// Someone guessing Ada's password elsewhere does not make Ada wait here.
	if _, person, address := counts(t, repo, attempt(a, "198.51.100.9", at.Add(time.Minute))); person.Count != 0 || address.Count != 0 {
		t.Errorf("another address: person %+v, address %+v", person, address)
	}
	id, person, _ := counts(t, repo, attempt(a, home, at.Add(2*time.Minute)))
	if person.Count != 3 || !person.Last.Equal(at.Add(2*time.Second)) {
		t.Errorf("person = %+v, want 3", person)
	}
	s, _ := account.NewSession(a.OwnerID(), at.Add(2*time.Minute))
	if err := repo.SignIn(context.Background(), id, s, account.TokenHash{}); err != nil {
		t.Fatal(err)
	}
	// Getting in clears the person's count, not the address's: an attacker
	// with an account of their own could keep resetting it.
	if _, person, address := counts(t, repo, attempt(a, home, at.Add(3*time.Minute))); person.Count != 0 || address.Count != 4 {
		t.Errorf("after getting in: person %+v, address %+v", person, address)
	}
	if _, person, address := counts(t, repo, attempt(a, home, at.Add(26*time.Hour))); person.Count != 0 || address.Count != 0 {
		t.Errorf("a day later: person %+v, address %+v", person, address)
	}
}

// Guesses sent at once must not all pass before the first is counted. The
// pause makes them overlap: without it they are so fast that they rarely do,
// and the test would pass even with no lock.
func TestSessionRepository_SimultaneousAttempts(t *testing.T) {
	_, repo, a := newSessionRepo(t)
	results := make(chan error, 12)
	for range 12 {
		go func() {
			_, err := repo.BeginAttempt(context.Background(), attempt(a, home, invitedAt), func(p, ad account.Failures) error {
				time.Sleep(20 * time.Millisecond)
				return account.CheckAttempt(p, ad, invitedAt)
			})
			results <- err
		}()
	}
	allowed := 0
	for range 12 {
		var wait *account.TooManyAttemptsError
		if err := <-results; err == nil {
			allowed++
		} else if !errors.As(err, &wait) {
			t.Errorf("error = %v", err)
		}
	}
	if allowed != 5 {
		t.Errorf("%d guesses passed, want 5", allowed)
	}
}

// Whatever was typed as an e-mail may be a password in the wrong field.
func TestSessionRepository_LogKeepsNoTypedText(t *testing.T) {
	db, repo, _ := newSessionRepo(t)
	counts(t, repo, account.NewAttempt(mustEmail(t, "my-secret@typo.com"), "", home, invitedAt))
	var n int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM security_events e WHERE row_to_json(e)::text ILIKE '%my-secret%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d events show what was typed, %v", n, err)
	}
}

func TestSessionRepository_OldDataIsErased(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	ctx := context.Background()
	id, _, _ := counts(t, repo, attempt(a, home, invitedAt))
	old, _ := account.NewSession(a.OwnerID(), invitedAt)
	if err := repo.SignIn(ctx, id, old, account.TokenHash{}); err != nil {
		t.Fatal(err)
	}
	later := invitedAt.Add(90 * 24 * time.Hour)
	id, _, _ = counts(t, repo, attempt(a, home, later))
	s, _ := account.NewSession(a.OwnerID(), later)
	if err := repo.SignIn(ctx, id, s, account.TokenHash{}); err != nil {
		t.Fatal(err)
	}
	if e, n := rowCount(t, db, "security_events"), rowCount(t, db, "sessions"); e != 1 || n != 1 {
		t.Errorf("%d events and %d sessions, want only the new ones", e, n)
	}
}

func TestSessionRepository_SignInReplacesPrevious(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	var previous account.TokenHash
	for range 2 {
		id, _, _ := counts(t, repo, attempt(a, home, invitedAt))
		s, _ := account.NewSession(a.OwnerID(), invitedAt)
		if err := repo.SignIn(context.Background(), id, s, previous); err != nil {
			t.Fatal(err)
		}
		previous = s.TokenHash()
	}
	if n := rowCount(t, db, "sessions"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
}

// Disabling cuts the access at once, and enabling does not bring old
// sessions back.
func TestSessionRepository_DisablingEndsSessions(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	ctx, accounts := context.Background(), NewAccountRepository(db)
	id, _, _ := counts(t, repo, attempt(a, home, invitedAt))
	s, _ := account.NewSession(a.OwnerID(), invitedAt)
	if err := repo.SignIn(ctx, id, s, account.TokenHash{}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SetDisabled(ctx, a.Disable(invitedAt)); err != nil {
		t.Fatal(err)
	}
	// A sign-in that had already checked the password when it was disabled.
	late, _ := account.NewSession(a.OwnerID(), invitedAt)
	if err := repo.SignIn(ctx, id, late, account.TokenHash{}); !errors.Is(err, account.ErrCredentials) {
		t.Errorf("late sign-in: %v, want ErrCredentials", err)
	}
	if err := accounts.SetDisabled(ctx, a.Enable()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.FindSession(ctx, s.TokenHash()); !errors.Is(err, account.ErrSessionInvalid) {
		t.Errorf("the old session came back: %v", err)
	}
}

func mustEmail(t *testing.T, s string) account.Email {
	t.Helper()
	e, err := account.ParseEmail(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
