package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// SessionRepository also implements account.ProfileRepository: the changes
// people make to their own account touch the same tables.
var _ account.ProfileRepository = (*SessionRepository)(nil)

// How many entries of the security log are shown. Wrong passwords have their
// own share: a stranger can make as many as they like, and would push out the
// ones that matter.
const (
	shownEvents   = 20
	shownMistakes = 5
)

func (r *SessionRepository) FindProfile(ctx context.Context, id owner.ID) (account.Profile, error) {
	var p account.Profile
	var email string
	err := r.db.QueryRow(ctx, `SELECT email, created_at, (SELECT count(*) FROM recovery_codes WHERE owner_id = $1)
		FROM accounts WHERE owner_id = $1`, string(id)).Scan(&email, &p.CreatedAt, &p.RecoveryCodes)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, account.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if p.Email, err = account.ParseEmail(email); err != nil {
		return p, err
	}
	rows, err := r.db.Query(ctx, `SELECT token_hash, created_at, last_used_at, address FROM sessions
		WHERE owner_id = $1 ORDER BY last_used_at DESC`, string(id))
	if err != nil {
		return p, err
	}
	p.Sessions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (o account.OpenSession, err error) {
		var hash []byte
		var createdAt, lastUsedAt time.Time
		if err := row.Scan(&hash, &createdAt, &lastUsedAt, &o.Address); err != nil {
			return o, err
		}
		o.Session = account.RestoreSession(account.TokenHash(hash), id, createdAt, lastUsedAt)
		return o, nil
	})
	if err != nil {
		return p, fmt.Errorf("reading the sessions: %w", err)
	}
	// A right password without the code after it is the sign that someone else
	// knows it, so it is shown unless a sign-in from the same address
	// finished it. The other two kinds are only steps of the changes listed.
	rows, err = r.db.Query(ctx, `SELECT at, kind, address FROM (
		(SELECT id, at, kind, address FROM security_events e
		WHERE owner_id = $1 AND kind NOT IN ('password_confirmed', 'code_accepted', 'sign_in_failed')
		  AND NOT (kind = 'password_accepted' AND EXISTS (SELECT 1 FROM security_events s
		      WHERE s.owner_id = $1 AND s.kind = 'signed_in' AND s.address = e.address AND s.id > e.id AND s.at < e.at + $3::interval))
		ORDER BY id DESC LIMIT $2)
		UNION ALL
		(SELECT id, at, kind, address FROM security_events WHERE owner_id = $1 AND kind = 'sign_in_failed' ORDER BY id DESC LIMIT $4)
		) shown ORDER BY id DESC`, string(id), shownEvents, account.ChallengeLife, shownMistakes)
	if err != nil {
		return p, err
	}
	if p.Events, err = pgx.CollectRows(rows, pgx.RowToStructByPos[account.Event]); err != nil {
		return p, fmt.Errorf("reading the events: %w", err)
	}
	return p, nil
}

func (r *SessionRepository) FindSecondFactor(ctx context.Context, id owner.ID) (account.SecondFactor, error) {
	var sealed []byte
	var lastStep int64
	if err := r.db.QueryRow(ctx, `SELECT secret, last_step FROM second_factors WHERE owner_id = $1`, string(id)).Scan(&sealed, &lastStep); err != nil {
		return account.SecondFactor{}, err
	}
	secret, err := r.box.Open(sealed, string(id))
	return account.RestoreSecondFactor(secret, lastStep), err
}

func (r *SessionRepository) ConfirmPassword(ctx context.Context, attemptID int64) error {
	return setKind(ctx, r.db, attemptID, "password_confirmed")
}

func (r *SessionRepository) ChangePassword(ctx context.Context, a account.Account, newHash string, by account.Change) error {
	id := string(by.OwnerID)
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		err := changeOne(ctx, tx, account.ErrCredentials, `UPDATE accounts SET password_hash = $3
			WHERE owner_id = $1 AND password_hash = $2 AND disabled_at IS NULL`, id, a.PasswordHash(), newHash)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_links WHERE owner_id = $1`, id); err != nil {
			return err
		}
		if err := endOthers(ctx, tx, by); err != nil {
			return err
		}
		return logChange(ctx, tx, "password_changed", by)
	})
}

func (r *SessionRepository) SaveOffer(ctx context.Context, attemptID int64, step account.SecondStep, offer account.Challenge) error {
	session, id, at := offer.TokenHash(), string(offer.OwnerID()), offer.CreatedAt().UTC()
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := r.applyStep(ctx, tx, id, step, at); err != nil {
			return err
		}
		// From sessions: only while the session exists, and only its owner's.
		err := changeOne(ctx, tx, account.ErrSessionInvalid, `INSERT INTO second_factor_offers (session_hash, secret, created_at)
			SELECT token_hash, $3, $4 FROM sessions WHERE token_hash = $1 AND owner_id = $2
			ON CONFLICT (session_hash) DO UPDATE SET secret = excluded.secret, created_at = excluded.created_at`,
			session[:], id, r.box.Seal(offer.Factor().Secret(), id), at)
		if err != nil {
			return err
		}
		return setKind(ctx, tx, attemptID, "code_accepted")
	})
}

func (r *SessionRepository) FindOffer(ctx context.Context, id owner.ID, session account.TokenHash) (account.Challenge, error) {
	var sealed []byte
	var createdAt time.Time
	err := r.db.QueryRow(ctx, `SELECT o.secret, o.created_at FROM second_factor_offers o JOIN sessions s ON s.token_hash = o.session_hash
		WHERE o.session_hash = $1 AND s.owner_id = $2`, session[:], string(id)).Scan(&sealed, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Challenge{}, account.ErrChallengeInvalid
	}
	if err != nil {
		return account.Challenge{}, fmt.Errorf("reading the offer: %w", err)
	}
	secret, err := r.box.Open(sealed, string(id))
	if err != nil {
		return account.Challenge{}, err
	}
	return account.RestoreChallenge(session, id, account.RestoreSecondFactor(secret, 0), true, createdAt), nil
}

func (r *SessionRepository) ReplaceSecondFactor(ctx context.Context, attemptID int64, step account.SecondStep, by account.Change) error {
	id := string(by.OwnerID)
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, id); err != nil {
			return err
		}
		if err := changeOne(ctx, tx, account.ErrChallengeInvalid, `DELETE FROM second_factor_offers WHERE session_hash = $1`, by.Session[:]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM second_factors WHERE owner_id = $1`, id); err != nil { // its recovery codes go with it
			return err
		}
		if err := r.applyStep(ctx, tx, id, step, by.At.UTC()); err != nil {
			return err
		}
		if err := endOthers(ctx, tx, by); err != nil {
			return err
		}
		if err := setKind(ctx, tx, attemptID, "code_accepted"); err != nil {
			return err
		}
		return logChange(ctx, tx, "second_factor_changed", by)
	})
}

func (r *SessionRepository) ReplaceRecoveryCodes(ctx context.Context, attemptID int64, step account.SecondStep, codes []account.TokenHash, by account.Change) error {
	id := string(by.OwnerID)
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, id); err != nil {
			return err
		}
		if err := r.applyStep(ctx, tx, id, step, by.At.UTC()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE owner_id = $1`, id); err != nil {
			return err
		}
		if err := insertCodes(ctx, tx, id, codes); err != nil {
			return err
		}
		if err := setKind(ctx, tx, attemptID, "code_accepted"); err != nil {
			return err
		}
		return logChange(ctx, tx, "recovery_codes_changed", by)
	})
}

func (r *SessionRepository) EndOtherSessions(ctx context.Context, by account.Change) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, string(by.OwnerID)); err != nil {
			return err
		}
		if err := endOthers(ctx, tx, by); err != nil {
			return err
		}
		return logChange(ctx, tx, "sessions_ended", by)
	})
}

// ownedTables hold what belongs to an Owner, each before the ones it points
// to. One left out does not survive unnoticed: it still points to owners, so
// the last DELETE fails and nothing is erased.
var ownedTables = []string{
	"cover_letters", "tailored_resumes", "job_postings", "resume_versions", "coverage_ignored_terms",
	"import_usages", "chat_usages", "question_usages", "llm_calls",
	"sessions", "sign_in_challenges", "recovery_links", "second_factors", "security_events", "accounts",
}

func (r *SessionRepository) Delete(ctx context.Context, step account.SecondStep, e account.Email) error {
	subject := account.NewAttempt(e, "", "", time.Time{}).Subject
	return asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		if err := lockAccount(ctx, tx, ownerID); err != nil {
			return err
		}
		// Whatever is being saved for this Owner right now waits, and then
		// fails: nothing is written behind the deletion.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM owners WHERE id = $1 FOR UPDATE`, ownerID); err != nil {
			return err
		}
		if err := r.applyStep(ctx, tx, ownerID, step, time.Time{}); err != nil {
			return err
		}
		for _, table := range ownedTables {
			if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE owner_id = $1`, ownerID); err != nil {
				return fmt.Errorf("erasing %s: %w", table, err)
			}
		}
		// What refers to the person by e-mail only.
		if _, err := tx.Exec(ctx, `DELETE FROM security_events WHERE subject = $1`, subject[:]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE owner_id = $1 OR email = $2`, ownerID, e.String()); err != nil {
			return err
		}
		return changeOne(ctx, tx, account.ErrNotFound, `DELETE FROM owners WHERE id = $1`, ownerID)
	})
}

// lockAccount comes first in every change (see AcceptPassword): sign-ins
// under way wait and then see it.
func lockAccount(ctx context.Context, tx pgx.Tx, id string) error {
	return changeOne(ctx, tx, account.ErrNotFound, `SELECT 1 FROM accounts WHERE owner_id = $1 FOR UPDATE`, id)
}

// endOthers ends the other Sessions and any sign-in not finished.
func endOthers(ctx context.Context, tx pgx.Tx, by account.Change) error {
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE owner_id = $1 AND token_hash <> $2`, string(by.OwnerID), by.Session[:]); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM sign_in_challenges WHERE owner_id = $1`, string(by.OwnerID))
	return err
}

func logChange(ctx context.Context, tx pgx.Tx, kind string, by account.Change) error {
	_, err := tx.Exec(ctx, `INSERT INTO security_events (at, kind, address, owner_id) VALUES ($1, $2, $3, $4)`,
		by.At.UTC(), kind, by.Address, string(by.OwnerID))
	return err
}
