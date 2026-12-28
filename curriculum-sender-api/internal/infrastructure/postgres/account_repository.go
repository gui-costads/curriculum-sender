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
)

// ErrSeveralOwners: more than one Owner has no Account, so nothing says
// whose data an invitation should hand over.
var ErrSeveralOwners = errors.New("the data of several owners has no account")

// AccountRepository implements account.Repository. It does not go through
// asOwner: accounts and invitations are read to find out who the Owner is.
type AccountRepository struct {
	db *pgxpool.Pool
}

func NewAccountRepository(db *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{db: db}
}

func (r *AccountRepository) UnclaimedOwner(ctx context.Context) (owner.ID, error) {
	rows, err := r.db.Query(ctx, `SELECT id::text FROM owners o
		WHERE NOT EXISTS (SELECT 1 FROM accounts a WHERE a.owner_id = o.id) LIMIT 2`)
	if err != nil {
		return "", err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	switch len(ids) {
	case 0:
		return "", account.ErrNoExistingData
	case 1:
		return owner.ParseID(ids[0])
	default:
		return "", ErrSeveralOwners // never guess whose data to hand over
	}
}

func (r *AccountRepository) SaveInvitation(ctx context.Context, inv account.Invitation) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1)`, inv.Email().String()).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return account.ErrEmailTaken
		}
		hash, ownerID := inv.TokenHash(), nullable(string(inv.OwnerID()))
		// Expired ones go too: there is no reason to keep those e-mails.
		if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE email = $1 OR owner_id = $2 OR expires_at <= $3`,
			inv.Email().String(), ownerID, inv.CreatedAt().UTC()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO invitations (token_hash, email, owner_id, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
			hash[:], inv.Email().String(), ownerID, inv.CreatedAt().UTC(), inv.ExpiresAt().UTC())
		return err
	})
}

func (r *AccountRepository) FindInvitation(ctx context.Context, hash account.TokenHash) (account.Invitation, error) {
	var email, ownerID string
	var createdAt, expiresAt time.Time
	err := r.db.QueryRow(ctx, `SELECT email, coalesce(owner_id::text, ''), created_at, expires_at FROM invitations WHERE token_hash = $1`, hash[:]).
		Scan(&email, &ownerID, &createdAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Invitation{}, account.ErrInvitationInvalid
	}
	if err != nil {
		return account.Invitation{}, err
	}
	return account.RestoreInvitation(hash, email, ownerID, createdAt, expiresAt)
}

func (r *AccountRepository) Create(ctx context.Context, a account.Account, spent account.TokenHash) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// Deleting comes first and locks the row: of two people with the same
		// link, the second waits here and then finds nothing to delete.
		tag, err := tx.Exec(ctx, `DELETE FROM invitations WHERE token_hash = $1 AND email = $2`, spent[:], a.Email().String())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return account.ErrInvitationInvalid
		}
		if _, err := tx.Exec(ctx, `INSERT INTO owners (id, created_at) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
			string(a.OwnerID()), a.CreatedAt().UTC()); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO accounts (owner_id, email, password_hash, created_at) VALUES ($1, $2, $3, $4)`,
			string(a.OwnerID()), a.Email().String(), a.PasswordHash(), a.CreatedAt().UTC())
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "accounts_email_key" {
		return account.ErrEmailTaken
	}
	return err
}

func (r *AccountRepository) FindByEmail(ctx context.Context, e account.Email) (account.Account, error) {
	return r.find(ctx, "email", e.String())
}

func (r *AccountRepository) FindByOwner(ctx context.Context, id owner.ID) (account.Account, error) {
	return r.find(ctx, "owner_id", string(id))
}

// find looks by one of the two columns above, never by text from outside.
func (r *AccountRepository) find(ctx context.Context, column, value string) (account.Account, error) {
	var ownerID, email, hash string
	var createdAt time.Time
	var disabledAt *time.Time // NULL while active
	err := r.db.QueryRow(ctx, `SELECT owner_id::text, email, password_hash, created_at, disabled_at FROM accounts WHERE `+column+` = $1`, value).
		Scan(&ownerID, &email, &hash, &createdAt, &disabledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Account{}, account.ErrNotFound
	}
	if err != nil {
		return account.Account{}, fmt.Errorf("reading the account: %w", err)
	}
	var off time.Time
	if disabledAt != nil {
		off = *disabledAt
	}
	return account.Restore(ownerID, email, hash, createdAt, off)
}

func (r *AccountRepository) SetDisabled(ctx context.Context, a account.Account) error {
	var off *time.Time
	if !a.Active() {
		at := a.DisabledAt().UTC()
		off = &at
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE accounts SET disabled_at = $2 WHERE owner_id = $1`, string(a.OwnerID()), off)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return account.ErrNotFound
		}
		if a.Active() {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_links WHERE owner_id = $1`, string(a.OwnerID())); err != nil {
			return err
		}
		return endAccess(ctx, tx, a.OwnerID())
	})
}

func (r *AccountRepository) SetMonthlyLimit(ctx context.Context, id owner.ID, microUSD int64) error {
	tag, err := r.db.Exec(ctx, `UPDATE accounts SET monthly_limit_micro_usd = $2 WHERE owner_id = $1`, string(id), microUSD)
	if err == nil && tag.RowsAffected() == 0 {
		err = account.ErrNotFound
	}
	return err
}

// endAccess ends an Account's Sessions and unfinished sign-ins. The caller
// has already changed the row in accounts, which makes the sign-ins under way
// wait and then see the change.
func endAccess(ctx context.Context, tx pgx.Tx, id owner.ID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE owner_id = $1`, string(id)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM sign_in_challenges WHERE owner_id = $1`, string(id))
	return err
}

func (r *AccountRepository) SaveRecoveryLink(ctx context.Context, l account.RecoveryLink) error {
	hash := l.TokenHash()
	_, err := r.db.Exec(ctx, `INSERT INTO recovery_links (token_hash, owner_id, reset_second_factor, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (owner_id) DO UPDATE SET token_hash = excluded.token_hash, reset_second_factor = excluded.reset_second_factor,
			created_at = excluded.created_at, expires_at = excluded.expires_at`,
		hash[:], string(l.OwnerID()), l.ResetsSecondFactor(), l.CreatedAt().UTC(), l.ExpiresAt().UTC())
	return err
}

func (r *AccountRepository) FindRecoveryLink(ctx context.Context, hash account.TokenHash) (account.RecoveryLink, error) {
	var ownerID, email string
	var reset bool
	var createdAt, expiresAt time.Time
	err := r.db.QueryRow(ctx, `SELECT l.owner_id::text, a.email, l.reset_second_factor, l.created_at, l.expires_at
		FROM recovery_links l JOIN accounts a USING (owner_id) WHERE l.token_hash = $1 AND a.disabled_at IS NULL`, hash[:]).
		Scan(&ownerID, &email, &reset, &createdAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.RecoveryLink{}, account.ErrRecoveryInvalid
	}
	if err != nil {
		return account.RecoveryLink{}, err
	}
	id, err := owner.ParseID(ownerID)
	if err != nil {
		return account.RecoveryLink{}, err
	}
	e, err := account.ParseEmail(email)
	return account.RestoreRecoveryLink(hash, id, e, reset, createdAt, expiresAt), err
}

func (r *AccountRepository) ResetPassword(ctx context.Context, l account.RecoveryLink, passwordHash, address string, at time.Time) error {
	hash, id := l.TokenHash(), string(l.OwnerID())
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// accounts first, as in every change to an Account: always locking in
		// the same order avoids two requests waiting for each other.
		tag, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2 WHERE owner_id = $1 AND disabled_at IS NULL`, id, passwordHash)
		if err != nil {
			return err
		}
		spent, err := tx.Exec(ctx, `DELETE FROM recovery_links WHERE token_hash = $1 AND owner_id = $2`, hash[:], id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 || spent.RowsAffected() == 0 {
			return account.ErrRecoveryInvalid // undoes the new password
		}
		if l.ResetsSecondFactor() { // its recovery codes go with it
			if _, err := tx.Exec(ctx, `DELETE FROM second_factors WHERE owner_id = $1`, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO security_events (at, kind, address, owner_id) VALUES ($1, 'password_reset', $2, $3)`, at.UTC(), address, id); err != nil {
			return err
		}
		return endAccess(ctx, tx, l.OwnerID())
	})
}

// nullable turns "" into NULL.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
