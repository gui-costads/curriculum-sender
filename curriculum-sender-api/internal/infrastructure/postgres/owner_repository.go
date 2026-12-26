package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// ErrSeveralOwners: without login nothing says which Owner is asking.
var ErrSeveralOwners = errors.New("the installation has several owners, but there is no login to tell them apart")

// OwnerRepository reads and creates Owners. The owners table has no
// row-level security: it holds only IDs, and is read before anyone is
// identified.
type OwnerRepository struct {
	db *pgxpool.Pool
}

func NewOwnerRepository(db *pgxpool.Pool) *OwnerRepository {
	return &OwnerRepository{db: db}
}

// Sole returns the installation's only Owner, creating it in a new
// installation. It exists while there is no login; with more than one Owner
// it fails instead of guessing.
func (r *OwnerRepository) Sole(ctx context.Context, now time.Time) (owner.ID, error) {
	var id owner.ID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// Two processes starting together must not create one Owner each.
		if _, err := tx.Exec(ctx, `LOCK TABLE owners IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text FROM owners LIMIT 2`)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		switch len(ids) {
		case 0:
			id = owner.NewID()
			_, err = tx.Exec(ctx, `INSERT INTO owners (id, created_at) VALUES ($1, $2)`, string(id), now.UTC())
			return err
		case 1:
			id, err = owner.ParseID(ids[0])
			return err
		default:
			return ErrSeveralOwners
		}
	})
	if err != nil {
		return "", fmt.Errorf("finding the owner: %w", err)
	}
	return id, nil
}
