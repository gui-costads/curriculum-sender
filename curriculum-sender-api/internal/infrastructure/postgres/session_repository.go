package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
)

// SessionRepository implements account.SessionRepository. Like
// AccountRepository, it works before the Owner is known.
type SessionRepository struct {
	db  *pgxpool.Pool
	box *secretbox.Box // encrypts the second factors, each for its Owner
}

func NewSessionRepository(db *pgxpool.Pool, box *secretbox.Box) *SessionRepository {
	return &SessionRepository{db: db, box: box}
}

func (r *SessionRepository) BeginAttempt(ctx context.Context, a account.Attempt, rule account.AttemptRule) (id int64, err error) {
	at := a.At.UTC()
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, "sign-in "+a.Network); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM security_events WHERE at <= $1`, at.Add(-account.EventLife)); err != nil {
			return err
		}
		person, err := failures(ctx, tx, `SELECT count(*), max(at) FROM security_events
			WHERE address = $1 AND kind = 'sign_in_failed' AND at > $2 AND subject = $3
			  AND id > coalesce((SELECT max(id) FROM security_events
			                      WHERE address = $1 AND kind IN ('password_accepted', 'password_confirmed', 'signed_in') AND subject = $3), 0)`,
			a.Address, at.Add(-account.PersonWindow), a.Subject[:])
		if err != nil {
			return err
		}
		address, err := failures(ctx, tx, `SELECT count(*), max(at) FROM security_events
			WHERE address = $1 AND kind = 'sign_in_failed' AND at > $2`,
			a.Address, at.Add(-account.AddressWindow))
		if err != nil {
			return err
		}
		network, err := failures(ctx, tx, `SELECT count(*), max(at) FROM security_events
			WHERE network = $1 AND kind = 'sign_in_failed' AND at > $2`,
			a.Network, at.Add(-account.AddressWindow))
		if err != nil {
			return err
		}
		if err := rule(person, address, network); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO security_events (at, kind, address, network, subject, owner_id)
			VALUES ($1, 'sign_in_failed', $2, $3, $4, $5) RETURNING id`,
			at, a.Address, a.Network, a.Subject[:], nullable(string(a.OwnerID))).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("recording the attempt: %w", err)
	}
	return id, nil
}

// oneAtATime makes the attempts that count together wait for each other until
// the transaction ends: without it, simultaneous guesses would all see the
// same count.
func oneAtATime(ctx context.Context, tx pgx.Tx, what string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, what)
	return err
}

func failures(ctx context.Context, tx pgx.Tx, sql string, args ...any) (f account.Failures, err error) {
	var last *time.Time // NULL without failures
	if err := tx.QueryRow(ctx, sql, args...).Scan(&f.Count, &last); err != nil {
		return f, err
	}
	if last != nil {
		f.Last = *last
	}
	return f, nil
}

func (r *SessionRepository) HasSecondFactor(ctx context.Context, id owner.ID) (has bool, err error) {
	err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM second_factors WHERE owner_id = $1)`, string(id)).Scan(&has)
	return has, err
}

func (r *SessionRepository) AcceptPassword(ctx context.Context, attemptID int64, a account.Account, c account.Challenge) error {
	hash, at := c.TokenHash(), c.CreatedAt().UTC()
	var setup []byte // NULL when there is a second factor already
	if c.Setup() {
		setup = r.box.Seal(c.Factor().Secret(), string(c.OwnerID()))
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// FOR SHARE makes this wait for a change to the account that is under
		// way, and the other way around: disabling it or changing its password
		// misses no sign-in.
		tag, err := tx.Exec(ctx, `INSERT INTO sign_in_challenges (token_hash, owner_id, setup_secret, created_at)
			SELECT $1, owner_id, $4, $5 FROM accounts WHERE owner_id = $2 AND password_hash = $3 AND disabled_at IS NULL FOR SHARE`,
			hash[:], string(a.OwnerID()), a.PasswordHash(), setup, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return account.ErrCredentials
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sign_in_challenges WHERE created_at <= $1`, at.Add(-account.ChallengeLife)); err != nil {
			return err
		}
		return setKind(ctx, tx, attemptID, "password_accepted")
	})
}

func (r *SessionRepository) FindChallenge(ctx context.Context, hash account.TokenHash) (account.Challenge, account.Email, error) {
	fail := func(err error) (account.Challenge, account.Email, error) {
		return account.Challenge{}, account.Email{}, err
	}
	var ownerID, email string
	var offered, stored []byte
	var lastStep int64
	var createdAt time.Time
	err := r.db.QueryRow(ctx, `SELECT c.owner_id::text, a.email, c.setup_secret, f.secret, coalesce(f.last_step, 0), c.created_at
		FROM sign_in_challenges c JOIN accounts a USING (owner_id) LEFT JOIN second_factors f USING (owner_id)
		WHERE c.token_hash = $1 AND a.disabled_at IS NULL`, hash[:]).
		Scan(&ownerID, &email, &offered, &stored, &lastStep, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(account.ErrChallengeInvalid)
	}
	if err != nil {
		return fail(fmt.Errorf("reading the challenge: %w", err))
	}
	id, err := owner.ParseID(ownerID)
	if err != nil {
		return fail(err)
	}
	e, err := account.ParseEmail(email)
	if err != nil {
		return fail(err)
	}
	setup, sealed := offered != nil, offered
	if !setup {
		sealed = stored
	}
	if sealed == nil || setup == (stored != nil) {
		return fail(account.ErrChallengeInvalid) // the second factor changed since the password
	}
	secret, err := r.box.Open(sealed, ownerID)
	if err != nil {
		return fail(err)
	}
	return account.RestoreChallenge(hash, id, account.RestoreSecondFactor(secret, lastStep), setup, createdAt), e, nil
}

func (r *SessionRepository) BeginCode(ctx context.Context, id owner.ID, address string, at time.Time, rule func(account.Failures) error) (attemptID int64, err error) {
	at = at.UTC()
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := oneAtATime(ctx, tx, "code "+string(id)); err != nil {
			return err
		}
		f, err := failures(ctx, tx, `SELECT count(*), max(at) FROM security_events
			WHERE owner_id = $1 AND kind = 'code_failed' AND at > $2
			  AND id > coalesce((SELECT max(id) FROM security_events WHERE owner_id = $1 AND kind IN ('signed_in', 'code_accepted')), 0)`,
			string(id), at.Add(-account.PersonWindow))
		if err != nil {
			return err
		}
		if err := rule(f); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO security_events (at, kind, address, owner_id) VALUES ($1, 'code_failed', $2, $3) RETURNING id`,
			at, address, string(id)).Scan(&attemptID)
	})
	if err != nil {
		return 0, fmt.Errorf("recording the code: %w", err)
	}
	return attemptID, nil
}

func (r *SessionRepository) SignIn(ctx context.Context, attemptID int64, c account.TokenHash, step account.SecondStep, s account.Session, previous account.TokenHash) error {
	hash, id, at := s.TokenHash(), string(s.OwnerID()), s.CreatedAt().UTC()
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// The account first (see AcceptPassword). If a change came before, the
		// challenge is already gone; if it comes after, it ends this session.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM accounts WHERE owner_id = $1 FOR SHARE`, id); err != nil {
			return err
		}
		if err := changeOne(ctx, tx, account.ErrChallengeInvalid, `DELETE FROM sign_in_challenges WHERE token_hash = $1 AND owner_id = $2`, c[:], id); err != nil {
			return err
		}
		if err := r.applyStep(ctx, tx, id, step, at); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, owner_id, created_at, last_used_at, address)
			VALUES ($1, $2, $3, $3, coalesce((SELECT address FROM security_events WHERE id = $4), ''))`, hash[:], id, at, attemptID); err != nil {
			return err
		}
		// Every session this old is over, whoever it belongs to.
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1 OR created_at <= $2`, previous[:], at.Add(-account.SessionLife)); err != nil {
			return err
		}
		return setKind(ctx, tx, attemptID, "signed_in")
	})
}

// applyStep stores what the code changed. Each write also checks, so of two
// requests with the same code only one gets in.
func (r *SessionRepository) applyStep(ctx context.Context, tx pgx.Tx, id string, step account.SecondStep, at time.Time) error {
	switch {
	case step.SpentCode != nil:
		return changeOne(ctx, tx, account.ErrCodeInvalid, `DELETE FROM recovery_codes WHERE owner_id = $1 AND code_hash = $2`, id, step.SpentCode[:])
	case step.NewCodes == nil:
		return changeOne(ctx, tx, account.ErrCodeInvalid, `UPDATE second_factors SET last_step = $2 WHERE owner_id = $1 AND last_step < $2`, id, step.Factor.LastStep())
	}
	// Never over an existing one: a setup left open would let the password
	// alone replace the second factor.
	err := changeOne(ctx, tx, account.ErrChallengeInvalid, `INSERT INTO second_factors (owner_id, secret, last_step, created_at)
		VALUES ($1, $2, $3, $4) ON CONFLICT (owner_id) DO NOTHING`, id, r.box.Seal(step.Factor.Secret(), id), step.Factor.LastStep(), at)
	if err != nil {
		return err
	}
	return insertCodes(ctx, tx, id, step.NewCodes)
}

func insertCodes(ctx context.Context, tx pgx.Tx, id string, codes []account.TokenHash) error {
	for _, code := range codes {
		if _, err := tx.Exec(ctx, `INSERT INTO recovery_codes (owner_id, code_hash) VALUES ($1, $2)`, id, code[:]); err != nil {
			return err
		}
	}
	return nil
}

// setKind says how an attempt, recorded as a mistake, ended.
func setKind(ctx context.Context, db interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, attemptID int64, kind string) error {
	_, err := db.Exec(ctx, `UPDATE security_events SET kind = $2 WHERE id = $1`, attemptID, kind)
	return err
}

// changeOne runs sql and returns none if it changed no row.
func changeOne(ctx context.Context, tx pgx.Tx, none error, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return none
	}
	return err
}

func (r *SessionRepository) FindSession(ctx context.Context, hash account.TokenHash) (account.Session, account.Email, error) {
	var ownerID, email string
	var createdAt, lastUsedAt time.Time
	err := r.db.QueryRow(ctx, `SELECT s.owner_id::text, a.email, s.created_at, s.last_used_at
		FROM sessions s JOIN accounts a USING (owner_id) WHERE s.token_hash = $1 AND a.disabled_at IS NULL`, hash[:]).
		Scan(&ownerID, &email, &createdAt, &lastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Session{}, account.Email{}, account.ErrSessionInvalid
	}
	if err != nil {
		return account.Session{}, account.Email{}, fmt.Errorf("reading the session: %w", err)
	}
	id, err := owner.ParseID(ownerID)
	if err != nil {
		return account.Session{}, account.Email{}, err
	}
	e, err := account.ParseEmail(email)
	return account.RestoreSession(hash, id, createdAt, lastUsedAt), e, err
}

func (r *SessionRepository) TouchSession(ctx context.Context, hash account.TokenHash, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE sessions SET last_used_at = $2 WHERE token_hash = $1`, hash[:], at.UTC())
	return err
}

func (r *SessionRepository) SignOut(ctx context.Context, hash account.TokenHash, address string, at time.Time) error {
	// One statement: the event exists only if a session was really deleted.
	_, err := r.db.Exec(ctx, `WITH gone AS (DELETE FROM sessions WHERE token_hash = $1 RETURNING owner_id)
		INSERT INTO security_events (at, kind, address, owner_id) SELECT $2, 'signed_out', $3, owner_id FROM gone`,
		hash[:], at.UTC(), address)
	return err
}
