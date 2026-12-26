package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// SessionRepository implements account.SessionRepository. Like
// AccountRepository, it works before the Owner is known.
type SessionRepository struct {
	db *pgxpool.Pool
}

func NewSessionRepository(db *pgxpool.Pool) *SessionRepository {
	return &SessionRepository{db: db}
}

func (r *SessionRepository) BeginAttempt(ctx context.Context, a account.Attempt, rule account.AttemptRule) (id int64, err error) {
	at := a.At.UTC()
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// One attempt per address at a time, until this transaction ends:
		// without it, simultaneous guesses would all see the same count.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "sign-in "+a.Address); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM security_events WHERE at <= $1`, at.Add(-account.EventLife)); err != nil {
			return err
		}
		person, err := failures(ctx, tx, `SELECT count(*), max(at) FROM security_events
			WHERE address = $1 AND kind = 'sign_in_failed' AND at > $2 AND subject = $3
			  AND id > coalesce((SELECT max(id) FROM security_events
			                      WHERE address = $1 AND kind = 'signed_in' AND subject = $3), 0)`,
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
		if err := rule(person, address); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO security_events (at, kind, address, subject, owner_id)
			VALUES ($1, 'sign_in_failed', $2, $3, $4) RETURNING id`,
			at, a.Address, a.Subject[:], nullable(string(a.OwnerID))).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("recording the attempt: %w", err)
	}
	return id, nil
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

func (r *SessionRepository) SignIn(ctx context.Context, attemptID int64, s account.Session, previous account.TokenHash) error {
	hash, at := s.TokenHash(), s.CreatedAt().UTC()
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// FOR SHARE makes this wait for a change to the account that is under
		// way, and the other way around: disabling misses no session.
		tag, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, owner_id, created_at, last_used_at)
			SELECT $1, owner_id, $3, $3 FROM accounts WHERE owner_id = $2 AND disabled_at IS NULL FOR SHARE`,
			hash[:], string(s.OwnerID()), at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return account.ErrCredentials
		}
		// Every session this old is over, whoever it belongs to.
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1 OR created_at <= $2`, previous[:], at.Add(-account.SessionLife)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE security_events SET kind = 'signed_in' WHERE id = $1`, attemptID)
		return err
	})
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
