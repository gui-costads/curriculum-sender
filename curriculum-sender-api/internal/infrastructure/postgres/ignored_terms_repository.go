package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// IgnoredTermsRepository implements tailoring.IgnoredTermsRepository on the
// coverage_ignored_terms table: one row per term.
type IgnoredTermsRepository struct {
	db *pgxpool.Pool
}

func NewIgnoredTermsRepository(db *pgxpool.Pool) *IgnoredTermsRepository {
	return &IgnoredTermsRepository{db: db}
}

func (r *IgnoredTermsRepository) Get(ctx context.Context) (tailoring.IgnoredTerms, error) {
	rows, err := r.db.Query(ctx, `SELECT term FROM coverage_ignored_terms`)
	if err != nil {
		return tailoring.IgnoredTerms{}, fmt.Errorf("reading ignored terms: %w", err)
	}
	// CollectRows reads every row with the given function and closes rows.
	terms, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("saving ignored terms: %w", err)
	}
	defer tx.Rollback(ctx) // no-op after Commit

	if _, err := tx.Exec(ctx, `DELETE FROM coverage_ignored_terms`); err != nil {
		return fmt.Errorf("saving ignored terms: %w", err)
	}
	for _, term := range t.Terms() {
		if _, err := tx.Exec(ctx, `INSERT INTO coverage_ignored_terms (term) VALUES ($1)`, term); err != nil {
			return fmt.Errorf("saving ignored terms: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("saving ignored terms: %w", err)
	}
	return nil
}
