//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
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
	return db, NewSessionRepository(db, testBox), a
}

var testBox, _ = secretbox.New(secretbox.NewKey())

// passwordOK is the first step done right.
func passwordOK(t *testing.T, r *SessionRepository, a account.Account, at time.Time) account.Challenge {
	t.Helper()
	ctx := context.Background()
	id, _, _ := counts(t, r, attempt(a, home, at))
	enrolled, err := r.HasSecondFactor(ctx, a.OwnerID())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := account.NewChallenge(a.OwnerID(), enrolled, at)
	if err := r.AcceptPassword(ctx, id, a, c); err != nil {
		t.Fatal(err)
	}
	found, _, err := r.FindChallenge(ctx, c.TokenHash())
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func beginCode(t *testing.T, r *SessionRepository, a account.Account, at time.Time) (id int64, seen account.Failures) {
	t.Helper()
	id, err := r.BeginCode(context.Background(), a.OwnerID(), home, at, func(f account.Failures) error { seen = f; return nil })
	if err != nil {
		t.Fatal(err)
	}
	return id, seen
}

// newStep is the result of a right code, one step after the last.
func newStep(c account.Challenge) account.SecondStep {
	step := account.SecondStep{Factor: account.RestoreSecondFactor(c.Factor().Secret(), c.Factor().LastStep()+1)}
	if c.Setup() {
		step.NewCodes = []account.TokenHash{account.HashToken("one"), account.HashToken("two")}
	}
	return step
}

// signIn does the whole sign-in.
func signIn(t *testing.T, r *SessionRepository, a account.Account, at time.Time, previous account.TokenHash) account.Session {
	t.Helper()
	c := passwordOK(t, r, a, at)
	id, _ := beginCode(t, r, a, at)
	s, _ := account.NewSession(a.OwnerID(), at)
	if err := r.SignIn(context.Background(), id, c.TokenHash(), newStep(c), s, previous); err != nil {
		t.Fatal(err)
	}
	return s
}

func attempt(a account.Account, address string, at time.Time) account.Attempt {
	return account.NewAttempt(a.Email(), a.OwnerID(), address, at)
}

// counts runs BeginAttempt and returns the failures it saw before it.
func counts(t *testing.T, r *SessionRepository, a account.Attempt) (id int64, person, address account.Failures) {
	t.Helper()
	id, err := r.BeginAttempt(context.Background(), a, func(p, ad, _ account.Failures) error {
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
	s := signIn(t, repo, a, at, account.TokenHash{})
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
	if err := db.QueryRow(ctx, `SELECT string_agg(kind, ',' ORDER BY id) FROM security_events WHERE owner_id = $1`, string(testOwner)).Scan(&kinds); err != nil || kinds != "password_accepted,signed_in,signed_out" {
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
	_, person, _ := counts(t, repo, attempt(a, home, at.Add(2*time.Minute)))
	if person.Count != 3 || !person.Last.Equal(at.Add(2*time.Second)) {
		t.Errorf("person = %+v, want 3", person)
	}
	passwordOK(t, repo, a, at.Add(2*time.Minute))
	// The right password clears the person's count, not the address's: an attacker
	// with an account of their own could keep resetting it.
	if _, person, address := counts(t, repo, attempt(a, home, at.Add(3*time.Minute))); person.Count != 0 || address.Count != 5 {
		t.Errorf("after the right password: person %+v, address %+v", person, address)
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
			_, err := repo.BeginAttempt(context.Background(), attempt(a, home, invitedAt), func(p, ad, n account.Failures) error {
				time.Sleep(20 * time.Millisecond)
				return account.CheckAttempt(p, ad, n, invitedAt)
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
	signIn(t, repo, a, invitedAt, account.TokenHash{})
	passwordOK(t, repo, a, invitedAt) // never answered
	signIn(t, repo, a, invitedAt.Add(90*24*time.Hour), account.TokenHash{})
	if e, n, c := rowCount(t, db, "security_events"), rowCount(t, db, "sessions"), rowCount(t, db, "sign_in_challenges"); e != 2 || n != 1 || c != 0 {
		t.Errorf("%d events, %d sessions, %d challenges; want only the new ones", e, n, c)
	}
}

func TestSessionRepository_SignInReplacesPrevious(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	var previous account.TokenHash
	for range 2 {
		previous = signIn(t, repo, a, invitedAt, previous).TokenHash()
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
	s := signIn(t, repo, a, invitedAt, account.TokenHash{})
	pending := passwordOK(t, repo, a, invitedAt)
	link, _, _ := account.NewRecoveryLink(a, false, invitedAt)
	if err := accounts.SaveRecoveryLink(ctx, link); err != nil {
		t.Fatal(err)
	}
	id, _, _ := counts(t, repo, attempt(a, home, invitedAt))
	if err := accounts.SetDisabled(ctx, a.Disable(invitedAt)); err != nil {
		t.Fatal(err)
	}
	// A sign-in that had already checked the password when it was disabled.
	late, _ := account.NewChallenge(a.OwnerID(), true, invitedAt)
	if err := repo.AcceptPassword(ctx, id, a, late); !errors.Is(err, account.ErrCredentials) {
		t.Errorf("late sign-in: %v, want ErrCredentials", err)
	}
	if err := accounts.SetDisabled(ctx, a.Enable()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.FindSession(ctx, s.TokenHash()); !errors.Is(err, account.ErrSessionInvalid) {
		t.Errorf("the old session came back: %v", err)
	}
	if _, _, err := repo.FindChallenge(ctx, pending.TokenHash()); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("the pending sign-in came back: %v", err)
	}
	if _, err := accounts.FindRecoveryLink(ctx, link.TokenHash()); !errors.Is(err, account.ErrRecoveryInvalid) {
		t.Errorf("the recovery link came back: %v", err)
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

// One IPv6 customer can have 65,536 addresses that count separately.
func TestSessionRepository_CountsTheNetwork(t *testing.T) {
	_, repo, a := newSessionRepo(t)
	var network account.Failures
	for _, address := range []string{"2001:db8:1:1::/64", "2001:db8:1:2::/64", "2001:db8:2:1::/64", "2001:db8:1:3::/64"} {
		_, err := repo.BeginAttempt(context.Background(), attempt(a, address, invitedAt), func(p, ad, n account.Failures) error {
			if p.Count != 0 || ad.Count != 0 {
				t.Errorf("%s: person %+v, address %+v", address, p, ad)
			}
			network = n
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if network.Count != 2 {
		t.Errorf("network = %+v, want the 2 mistakes of the same /48", network)
	}
}

func TestSessionRepository_SecondFactor(t *testing.T) {
	db, repo, a := newSessionRepo(t)
	ctx, at := context.Background(), invitedAt
	c := passwordOK(t, repo, a, at)
	if !c.Setup() || len(c.Factor().Secret()) != 20 || c.OwnerID() != testOwner {
		t.Fatalf("challenge = %+v", c)
	}
	secret := c.Factor().Secret()
	other := passwordOK(t, repo, a, at) // offered on another screen at the same time
	if string(other.Factor().Secret()) == string(secret) {
		t.Fatal("two setups share a secret")
	}
	store := func(c account.Challenge, step account.SecondStep) error {
		id, _ := beginCode(t, repo, a, at)
		s, _ := account.NewSession(a.OwnerID(), at)
		return repo.SignIn(ctx, id, c.TokenHash(), step, s, account.TokenHash{})
	}
	step := newStep(c)
	if err := store(c, step); err != nil {
		t.Fatal(err)
	}
	if err := store(c, step); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("the challenge worked twice: %v", err)
	}
	// Otherwise whoever knows only the password could replace the app.
	if err := store(other, newStep(other)); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("a second setup replaced the first: %v", err)
	}

	c = passwordOK(t, repo, a, at)
	if c.Setup() || string(c.Factor().Secret()) != string(secret) || c.Factor().LastStep() != 1 {
		t.Fatalf("after setting up: %+v", c)
	}
	if err := store(c, account.SecondStep{Factor: account.RestoreSecondFactor(secret, 1)}); !errors.Is(err, account.ErrCodeInvalid) {
		t.Errorf("a code already used by another request: %v", err)
	}
	unknown, one := account.HashToken("guess"), account.HashToken("one")
	if err := store(c, account.SecondStep{Factor: c.Factor(), SpentCode: &unknown}); !errors.Is(err, account.ErrCodeInvalid) {
		t.Errorf("unknown recovery code: %v", err)
	}
	if err := store(c, account.SecondStep{Factor: c.Factor(), SpentCode: &one}); err != nil {
		t.Errorf("recovery code, after refusals with the same challenge: %v", err)
	}
	c = passwordOK(t, repo, a, at)
	if err := store(c, account.SecondStep{Factor: c.Factor(), SpentCode: &one}); !errors.Is(err, account.ErrCodeInvalid) {
		t.Errorf("recovery code used twice: %v", err)
	}
	if n := rowCount(t, db, "sessions"); n != 2 {
		t.Errorf("%d sessions, want 2: a refusal must not start one", n)
	}
	var readable bool
	if err := db.QueryRow(ctx, "SELECT position($1::bytea IN secret) > 0 FROM second_factors", secret).Scan(&readable); err != nil || readable {
		t.Errorf("the secret is readable in the database: %v", err)
	}
}

func TestSessionRepository_CountsCodesFromAnywhere(t *testing.T) {
	_, repo, a := newSessionRepo(t)
	at := invitedAt
	for i := range 3 {
		if _, err := repo.BeginCode(context.Background(), a.OwnerID(), []string{home, "198.51.100.9", "::/64"}[i], at, func(account.Failures) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if _, seen := beginCode(t, repo, a, at.Add(time.Minute)); seen.Count != 3 || !seen.Last.Equal(at) {
		t.Errorf("seen = %+v, want 3", seen)
	}
	// The password alone clears nothing: whoever is guessing codes has it.
	passwordOK(t, repo, a, at.Add(2*time.Minute))
	if _, seen := beginCode(t, repo, a, at.Add(3*time.Minute)); seen.Count != 4 {
		t.Errorf("after the password again: %+v, want 4", seen)
	}
	signIn(t, repo, a, at.Add(4*time.Minute), account.TokenHash{})
	if _, seen := beginCode(t, repo, a, at.Add(5*time.Minute)); seen.Count != 0 {
		t.Errorf("after getting in: %+v", seen)
	}
}

func TestSessionRepository_SimultaneousCodes(t *testing.T) {
	_, repo, a := newSessionRepo(t)
	results := make(chan error, 12)
	for range 12 {
		go func() {
			_, err := repo.BeginCode(context.Background(), a.OwnerID(), home, invitedAt, func(f account.Failures) error {
				time.Sleep(20 * time.Millisecond)
				return account.CheckCodeAttempt(f, invitedAt)
			})
			results <- err
		}()
	}
	allowed := 0
	for range 12 {
		if <-results == nil {
			allowed++
		}
	}
	if allowed != 5 {
		t.Errorf("%d codes passed, want 5", allowed)
	}
}

func TestAccountRepository_ResetPassword(t *testing.T) {
	for _, removeFactor := range []bool{false, true} {
		db, repo, a := newSessionRepo(t)
		ctx, accounts, at := context.Background(), NewAccountRepository(db), invitedAt
		signIn(t, repo, a, at, account.TokenHash{})
		pending := passwordOK(t, repo, a, at)
		id, _, _ := counts(t, repo, attempt(a, home, at))

		replaced, _, _ := account.NewRecoveryLink(a, true, at)
		link, _, _ := account.NewRecoveryLink(a, removeFactor, at)
		for _, l := range []account.RecoveryLink{replaced, link} {
			if err := accounts.SaveRecoveryLink(ctx, l); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := accounts.FindRecoveryLink(ctx, replaced.TokenHash()); !errors.Is(err, account.ErrRecoveryInvalid) {
			t.Errorf("the replaced link still works: %v", err)
		}
		found, err := accounts.FindRecoveryLink(ctx, link.TokenHash())
		if err != nil || found.OwnerID() != a.OwnerID() || found.Email() != a.Email() || found.ResetsSecondFactor() != removeFactor || !found.ExpiresAt().Equal(link.ExpiresAt()) {
			t.Fatalf("FindRecoveryLink = %+v, %v", found, err)
		}
		if err := accounts.ResetPassword(ctx, found, "new hash", home, at); err != nil {
			t.Fatal(err)
		}
		if err := accounts.ResetPassword(ctx, found, "other hash", home, at); !errors.Is(err, account.ErrRecoveryInvalid) {
			t.Errorf("the link worked twice: %v", err)
		}
		if got, _ := accounts.FindByEmail(ctx, a.Email()); got.PasswordHash() != "new hash" {
			t.Errorf("hash = %q", got.PasswordHash())
		}
		if n := rowCount(t, db, "sessions"); n != 0 {
			t.Errorf("%d sessions survived", n)
		}
		if _, _, err := repo.FindChallenge(ctx, pending.TokenHash()); !errors.Is(err, account.ErrChallengeInvalid) {
			t.Errorf("a pending sign-in survived: %v", err)
		}
		// A sign-in that had already checked the old password.
		late, _ := account.NewChallenge(a.OwnerID(), true, at)
		if err := repo.AcceptPassword(ctx, id, a, late); !errors.Is(err, account.ErrCredentials) {
			t.Errorf("the old password still got in: %v", err)
		}
		if has, err := repo.HasSecondFactor(ctx, a.OwnerID()); err != nil || has == removeFactor {
			t.Errorf("removeFactor %v: has second factor = %v, %v", removeFactor, has, err)
		}
	}
}
