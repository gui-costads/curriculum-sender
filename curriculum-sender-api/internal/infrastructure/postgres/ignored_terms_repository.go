package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// IgnoredTermsRepository implements tailoring.IgnoredTermsRepository on the
// coverage_ignored_terms table: one row per Owner and term.
type IgnoredTermsRepository struct {
	db *pgxpool.Pool
}

func NewIgnoredTermsRepository(db *pgxpool.Pool) *IgnoredTermsRepository {
	return &IgnoredTermsRepository{db: db}
}

func (r *IgnoredTermsRepository) Get(ctx context.Context) (tailoring.IgnoredTerms, error) {
	var terms []string
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx, `SELECT term FROM coverage_ignored_terms WHERE owner_id = $1`, ownerID)
		if err != nil {
			return err
		}
		// CollectRows reads every row with the given function and closes rows.
		terms, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return tailoring.IgnoredTerms{}, fmt.Errorf("reading ignored terms: %w", err)
	}
	// Through the constructor, so a stored list obeys the same rules
	// (trimmed, no repeats, sorted).
	return tailoring.NewIgnoredTerms(terms)
}

// Save replaces the list in one transaction: a failure halfway keeps the
// old list instead of leaving half of it.
func (r *IgnoredTermsRepository) Save(ctx context.Context, t tailoring.IgnoredTerms) error {
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		if _, err := tx.Exec(ctx, `DELETE FROM coverage_ignored_terms WHERE owner_id = $1`, ownerID); err != nil {
			return err
		}
		for _, term := range t.Terms() {
			if _, err := tx.Exec(ctx, `INSERT INTO coverage_ignored_terms (owner_id, term) VALUES ($1, $2)`, ownerID, term); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("saving ignored terms: %w", err)
	}
	return nil
}
