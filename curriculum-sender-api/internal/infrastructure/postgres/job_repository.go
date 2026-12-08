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

func (r *JobRepository) FindByURL(ctx context.Context, u job.URL) (job.Posting, error) {
	var (
		id, rawURL, title, company string
		createdAt                  time.Time
	)
	// id::text: pgx would scan a uuid column into a [16]byte; as text it is
	// already in the canonical form the domain uses.
	err := r.db.QueryRow(ctx,
		`SELECT id::text, url, title, company, created_at FROM job_postings WHERE url = $1`,
		u.String(),
	).Scan(&id, &rawURL, &title, &company, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return job.Posting{}, job.ErrNotFound
	}
	if err != nil {
		return job.Posting{}, fmt.Errorf("finding job posting by URL: %w", err)
	}
	return job.RestorePosting(id, rawURL, title, company, createdAt.UTC())
}

func (r *JobRepository) Save(ctx context.Context, p job.Posting) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO job_postings (id, url, title, company, created_at) VALUES ($1, $2, $3, $4, $5)`,
		string(p.ID()), p.URL().String(), p.Title(), p.Company(), p.CreatedAt(),
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "job_postings_url_key" {
		return job.ErrURLConflict
	}
	if err != nil {
		return fmt.Errorf("saving job posting %s: %w", p.ID(), err)
	}
	return nil
}

// Compile-time check that the type satisfies the port.
var _ job.Repository = (*JobRepository)(nil)
