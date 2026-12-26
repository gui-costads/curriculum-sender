package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
)

// JobRepository implements job.Repository on the job_postings table.
type JobRepository struct {
	db *pgxpool.Pool
}

func NewJobRepository(db *pgxpool.Pool) *JobRepository {
	return &JobRepository{db: db}
}

// selectPosting is shared by every query that reads postings, so the column
// list and scanPosting stay in step.
// id::text: pgx would scan a uuid column into a [16]byte; as text it is
// already in the canonical form the domain uses. $1 is always the Owner.
const selectPosting = `SELECT id::text, url, title, company, created_at FROM job_postings WHERE owner_id = $1`

// scanPosting reads one row. pgx.Row (QueryRow) and pgx.Rows (Query) both
// have a Scan method, so this small interface accepts either.
func scanPosting(row interface{ Scan(dest ...any) error }) (job.Posting, error) {
	var (
		id, rawURL, title, company string
		createdAt                  time.Time
	)
	if err := row.Scan(&id, &rawURL, &title, &company, &createdAt); err != nil {
		return job.Posting{}, err
	}
	return job.RestorePosting(id, rawURL, title, company, createdAt.UTC())
}

func (r *JobRepository) FindByURL(ctx context.Context, u job.URL) (job.Posting, error) {
	return r.findOne(ctx, selectPosting+` AND url = $2`, u.String())
}

func (r *JobRepository) FindByID(ctx context.Context, id job.ID) (job.Posting, error) {
	return r.findOne(ctx, selectPosting+` AND id = $2`, string(id))
}

func (r *JobRepository) findOne(ctx context.Context, query string, arg any) (job.Posting, error) {
	var p job.Posting
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) (err error) {
		p, err = scanPosting(tx.QueryRow(ctx, query, ownerID, arg))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Posting{}, job.ErrNotFound
	}
	if err != nil {
		return job.Posting{}, fmt.Errorf("finding job posting: %w", err)
	}
	return p, nil
}

func (r *JobRepository) List(ctx context.Context) ([]job.Posting, error) {
	var list []job.Posting
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx, selectPosting+` ORDER BY created_at DESC, id`, ownerID)
		if err != nil {
			return err
		}
		// CollectRows iterates, scans each row and closes rows (even on error).
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (job.Posting, error) {
			return scanPosting(row)
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("listing job postings: %w", err)
	}
	return list, nil
}

func (r *JobRepository) Save(ctx context.Context, p job.Posting) error {
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO job_postings (owner_id, id, url, title, company, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			ownerID, string(p.ID()), p.URL().String(), p.Title(), p.Company(), p.CreatedAt(),
		)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "job_postings_owner_url_key" {
		return job.ErrURLConflict
	}
	if err != nil {
		return fmt.Errorf("saving job posting %s: %w", p.ID(), err)
	}
	return nil
}

// Compile-time check that the type satisfies the port.
var _ job.Repository = (*JobRepository)(nil)
