//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// left counts what still belongs to id in every table with an owner_id,
// straight from the catalog: a table added later is covered too.
func left(t *testing.T, r *SessionRepository, id owner.ID) map[string]int {
	t.Helper()
	ctx := owner.NewContext(context.Background(), id)
	found := map[string]int{}
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx, `SELECT table_name::text FROM information_schema.columns
			WHERE table_schema = current_schema() AND column_name = 'owner_id'`)
		if err != nil {
			return err
		}
		tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, table := range tables {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE owner_id = $1`, ownerID).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				found[table] = n
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestProfileRepository_DeleteLeavesNothing(t *testing.T) {
	db, r, a := newSessionRepo(t)
	ctx, at := asTestOwner(), invitedAt.Add(time.Hour)
	fillAsTestOwner(t, db)
	accounts := NewAccountRepository(db)
	s := signIn(t, r, a, at, account.TokenHash{})
	passwordOK(t, r, a, at) // an unfinished sign-in
	link, _, err := account.NewRecoveryLink(a, false, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveRecoveryLink(ctx, link); err != nil {
		t.Fatal(err)
	}
	offerID, _ := beginCode(t, r, a, at)
	spent := account.HashToken("one")
	if err := r.SaveOffer(ctx, offerID, account.SecondStep{SpentCode: &spent}, account.NewOffer(a.OwnerID(), s.TokenHash(), at)); err != nil {
		t.Fatal(err)
	}
	// Mistakes from before the account existed carry only the e-mail's hash.
	if _, err := db.Exec(ctx, `INSERT INTO security_events (at, kind, address, subject) VALUES (now(), 'sign_in_failed', 'x', $1)`,
		func() []byte { h := account.NewAttempt(a.Email(), "", "x", at).Subject; return h[:] }()); err != nil {
		t.Fatal(err)
	}
	// An invitation still waiting for this e-mail names the person too.
	if _, err := db.Exec(ctx, `INSERT INTO invitations (token_hash, email, created_at, expires_at) VALUES ('\x01', $1, now(), now())`, a.Email().String()); err != nil {
		t.Fatal(err)
	}
	// Someone else, with a row in the same tables.
	inv := invite(t, accounts, "bia@example.com", otherOwner, invitedAt)
	b := accept(t, inv)
	if err := accounts.Create(ctx, b, inv.TokenHash()); err != nil {
		t.Fatal(err)
	}
	signIn(t, r, b, at, account.TokenHash{})
	before := left(t, r, testOwner)
	if len(before) < 15 {
		t.Fatalf("only %v were filled: the test would prove little", before)
	}
	others := left(t, r, otherOwner)

	missing := account.HashToken("no such code")
	if err := r.Delete(ctx, account.SecondStep{SpentCode: &missing}, a.Email()); !errors.Is(err, account.ErrCodeInvalid) {
		t.Fatalf("with an unknown recovery code: %v", err)
	}
	if got := left(t, r, testOwner); len(got) != len(before) {
		t.Fatalf("a refused deletion changed something: %v", got)
	}
	two := account.HashToken("two")
	if err := r.Delete(ctx, account.SecondStep{SpentCode: &two}, a.Email()); err != nil {
		t.Fatal(err)
	}
	if got := left(t, r, testOwner); len(got) != 0 {
		t.Errorf("left behind: %v", got)
	}
	var n int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM owners WHERE id = $1) + (SELECT count(*) FROM security_events WHERE address = 'x')
		+ (SELECT count(*) FROM invitations)
		+ (SELECT count(*) FROM second_factor_offers)`, string(testOwner)).Scan(&n); err != nil || n != 0 {
		t.Errorf("owner, old mistakes, invitation or offer left: %d, %v", n, err)
	}
	if got := left(t, r, otherOwner); len(got) != len(others) {
		t.Errorf("someone else lost data: %v, had %v", got, others)
	}
}

func TestProfileRepository_Changes(t *testing.T) {
	db, r, a := newSessionRepo(t)
	ctx, at := context.Background(), invitedAt.Add(time.Hour)
	first := signIn(t, r, a, at, account.TokenHash{})
	mine := signIn(t, r, a, at.Add(time.Minute), account.TokenHash{})
	by := account.Change{OwnerID: a.OwnerID(), Session: mine.TokenHash(), Address: home, At: at.Add(time.Hour)}
	works := func(h account.TokenHash) bool { _, _, err := r.FindSession(ctx, h); return err == nil }

	p, err := r.FindProfile(ctx, a.OwnerID())
	if err != nil || p.Email != a.Email() || p.RecoveryCodes != 2 || len(p.Sessions) != 2 || p.Sessions[0].Address != home || len(p.Events) == 0 {
		t.Errorf("profile = %+v, %v", p, err)
	}

	link, _, _ := account.NewRecoveryLink(a, true, at)
	if err := NewAccountRepository(db).SaveRecoveryLink(ctx, link); err != nil {
		t.Fatal(err)
	}
	if err := r.ChangePassword(ctx, a, "new hash", by); err != nil {
		t.Fatal(err)
	}
	if works(first.TokenHash()) || !works(mine.TokenHash()) || rowCount(t, db, "recovery_links") != 0 {
		t.Error("want only this session kept, and no recovery link left")
	}
	if err := r.ChangePassword(ctx, a, "another", by); !errors.Is(err, account.ErrCredentials) {
		t.Errorf("the password checked is not the current one any more: %v", err)
	}

	// The offer belongs to one session and works once.
	one := account.HashToken("one")
	id, _ := beginCode(t, r, a, at)
	offer := account.NewOffer(a.OwnerID(), mine.TokenHash(), at)
	if err := r.SaveOffer(ctx, id, account.SecondStep{SpentCode: &one}, offer); err != nil {
		t.Fatal(err)
	}
	if _, err := r.FindOffer(ctx, a.OwnerID(), first.TokenHash()); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("another session's offer: %v", err)
	}
	if _, err := r.FindOffer(ctx, otherOwner, mine.TokenHash()); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("another person's offer: %v", err)
	}
	got, err := r.FindOffer(ctx, a.OwnerID(), mine.TokenHash())
	if err != nil || got.Factor().Key() != offer.Factor().Key() || !got.Setup() {
		t.Fatalf("offer = %+v, %v", got, err)
	}
	step := account.SecondStep{Factor: got.Factor(), NewCodes: []account.TokenHash{account.HashToken("three")}}
	beginCode(t, r, a, at) // a mistake
	id, _ = beginCode(t, r, a, at)
	if err := r.ReplaceSecondFactor(ctx, id, step, by); err != nil {
		t.Fatal(err)
	}
	if f, err := r.FindSecondFactor(ctx, a.OwnerID()); err != nil || f.Key() != offer.Factor().Key() || rowCount(t, db, "recovery_codes") != 1 {
		t.Errorf("factor not replaced, or the old codes still work: %v", err)
	}
	if _, seen := beginCode(t, r, a, at); seen.Count != 0 {
		t.Errorf("mistakes after activating: %+v", seen)
	}
	if err := r.ReplaceSecondFactor(ctx, id, step, by); !errors.Is(err, account.ErrChallengeInvalid) {
		t.Errorf("the same offer again: %v", err)
	}

	three := account.HashToken("three")
	id, _ = beginCode(t, r, a, at)
	if err := r.ReplaceRecoveryCodes(ctx, id, account.SecondStep{SpentCode: &three}, []account.TokenHash{one, account.HashToken("four")}, by); err != nil || rowCount(t, db, "recovery_codes") != 2 {
		t.Errorf("new codes: %v", err)
	}
	passwordOK(t, r, account.Account(mustFind(t, NewAccountRepository(db), a)), at)
	if err := r.EndOtherSessions(ctx, by); err != nil || !works(mine.TokenHash()) || rowCount(t, db, "sign_in_challenges") != 0 {
		t.Errorf("ending the others: %v", err)
	}
	if p, _ := r.FindProfile(ctx, a.OwnerID()); p.Events[0].At.Before(p.Events[len(p.Events)-1].At) {
		t.Errorf("events are not the latest first: %+v", p.Events)
	}
}

// A confirmation made right starts the counting over, as signing in does.
func TestProfileRepository_ConfirmingClearsTheMistakes(t *testing.T) {
	_, r, a := newSessionRepo(t)
	ctx, at := context.Background(), invitedAt.Add(time.Hour)
	signIn(t, r, a, at, account.TokenHash{})
	counts(t, r, attempt(a, home, at))
	id, person, _ := counts(t, r, attempt(a, home, at))
	if person.Count != 1 {
		t.Fatalf("before: %+v", person)
	}
	if err := r.ConfirmPassword(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, person, _ = counts(t, r, attempt(a, home, at)); person.Count != 0 {
		t.Errorf("after the right password: %+v", person)
	}
	beginCode(t, r, a, at)
	id, seen := beginCode(t, r, a, at)
	if seen.Count != 1 {
		t.Fatalf("codes before: %+v", seen)
	}
	one := account.HashToken("one")
	if err := r.ReplaceRecoveryCodes(ctx, id, account.SecondStep{SpentCode: &one}, nil, account.Change{OwnerID: a.OwnerID(), At: at}); err != nil {
		t.Fatal(err)
	}
	if _, seen = beginCode(t, r, a, at); seen.Count != 0 {
		t.Errorf("after the right code: %+v", seen)
	}
}

// A right password is worth showing only when the code never came: next to
// every normal sign-in it would be noise, and hide the case that matters.
func TestProfileRepository_ShowsThePasswordWithoutTheCode(t *testing.T) {
	_, r, a := newSessionRepo(t)
	ctx, at := context.Background(), invitedAt.Add(time.Hour)
	shown := func() (n int) {
		t.Helper()
		p, err := r.FindProfile(ctx, a.OwnerID())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range p.Events {
			if e.Kind == "password_accepted" {
				n++
			}
		}
		return n
	}
	signIn(t, r, a, at, account.TokenHash{})
	if n := shown(); n != 0 {
		t.Errorf("a finished sign-in shows %d", n)
	}
	// Someone else's, elsewhere, just before the person signs in at home.
	id, _, _ := counts(t, r, attempt(a, "198.51.100.9", at.Add(time.Hour)))
	c, _ := account.NewChallenge(a.OwnerID(), true, at.Add(time.Hour))
	if err := r.AcceptPassword(ctx, id, a, c); err != nil {
		t.Fatal(err)
	}
	signIn(t, r, a, at.Add(time.Hour), account.TokenHash{})
	if n := shown(); n != 1 {
		t.Errorf("from another address: %d shown, want 1", n)
	}
	// From the same address, but long before.
	passwordOK(t, r, a, at.Add(2*time.Hour))
	signIn(t, r, a, at.Add(3*time.Hour), account.TokenHash{})
	if n := shown(); n != 2 {
		t.Errorf("left unfinished: %d shown, want 2", n)
	}
}

// Whoever knows the password could otherwise hide that behind wrong ones,
// which anyone can make.
func TestProfileRepository_MistakesDoNotHideTheRest(t *testing.T) {
	_, r, a := newSessionRepo(t)
	at := invitedAt.Add(time.Hour)
	signIn(t, r, a, at, account.TokenHash{})
	for range 40 {
		counts(t, r, attempt(a, "198.51.100.9", at))
	}
	p, err := r.FindProfile(context.Background(), a.OwnerID())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Events) < 6 || len(p.Events) > 30 || p.Events[0].Kind != "sign_in_failed" || p.Events[len(p.Events)-1].Kind != "signed_in" {
		t.Errorf("%d events, want some mistakes and then the sign-in: %+v", len(p.Events), p.Events)
	}
}

func mustFind(t *testing.T, r *AccountRepository, a account.Account) account.Account {
	t.Helper()
	got, err := r.FindByOwner(context.Background(), a.OwnerID())
	if err != nil {
		t.Fatal(err)
	}
	return got
}
