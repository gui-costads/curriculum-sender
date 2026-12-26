package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// asOwner runs fn in a transaction that acts as the Owner in ctx; it is the
// only way the repositories reach the database. fn gets the Owner's ID for
// its own WHERE owner_id = $n; the setting below is the second barrier, read
// by the row-level security policies (migration 0010).
//
// It needs a transaction because connections are shared: set_config(..., true)
// lasts only until the transaction ends, so the next request that gets this
// connection starts with no Owner.
func asOwner(ctx context.Context, db *pgxpool.Pool, fn func(tx pgx.Tx, ownerID string) error) error {
	id, err := owner.FromContext(ctx)
	if err != nil {
		return err
	}
	// BeginFunc commits when fn returns nil and rolls back otherwise.
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.owner_id', $1, true)`, string(id)); err != nil {
			return fmt.Errorf("setting the owner: %w", err)
		}
		return fn(tx, string(id))
	})
}

// ErrUnsafeRole: the database user ignores row-level security.
var ErrUnsafeRole = errors.New("the database user ignores row-level security")

// CheckRole refuses a database user PostgreSQL exempts from row-level
// security: with it, a query that forgets the Owner would show everyone's
// data. The API does not start with one.
func CheckRole(ctx context.Context, db *pgxpool.Pool) error {
	var name string
	var super, bypass bool
	err := db.QueryRow(ctx, `SELECT rolname::text, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).
		Scan(&name, &super, &bypass)
	if err != nil {
		return fmt.Errorf("checking the database user: %w", err)
	}
	return roleProblem(name, super, bypass)
}

func roleProblem(name string, super, bypassRLS bool) error {
	if super || bypassRLS {
		return fmt.Errorf("%w: %q is a superuser or has BYPASSRLS; use an ordinary user in DATABASE_URL (see README)", ErrUnsafeRole, name)
	}
	return nil
}
