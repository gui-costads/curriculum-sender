package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
)

// uniqueViolation is the Postgres error code for a duplicate primary key.
const uniqueViolation = "23505"

// ResumeRepository implements resume.Repository on the resume_versions table.
type ResumeRepository struct {
	db *pgxpool.Pool
}

func NewResumeRepository(db *pgxpool.Pool) *ResumeRepository {
	return &ResumeRepository{db: db}
}

// $1 is always the Owner.
const selectVersion = `SELECT number, content, created_at FROM resume_versions WHERE owner_id = $1`

func (r *ResumeRepository) Latest(ctx context.Context) (resume.Version, error) {
	return r.findOne(ctx, selectVersion+` ORDER BY number DESC LIMIT 1`)
}

func (r *ResumeRepository) ByNumber(ctx context.Context, number int) (resume.Version, error) {
	v, err := r.findOne(ctx, selectVersion+` AND number = $2`, number)
	if errors.Is(err, resume.ErrNotFound) {
		return resume.Version{}, resume.ErrVersionNotFound
	}
	return v, err
}

func (r *ResumeRepository) findOne(ctx context.Context, query string, args ...any) (resume.Version, error) {
	var (
		number    int
		content   []byte
		createdAt time.Time
	)
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		return tx.QueryRow(ctx, query, append([]any{ownerID}, args...)...).Scan(&number, &content, &createdAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return resume.Version{}, resume.ErrNotFound
	}
	if err != nil {
		return resume.Version{}, fmt.Errorf("loading resume version: %w", err)
	}

	doc, err := resumejson.Unmarshal(content)
	if err != nil {
		return resume.Version{}, fmt.Errorf("decoding resume version %d: %w", number, err)
	}
	return resume.RestoreVersion(number, doc, createdAt.UTC())
}

func (r *ResumeRepository) Save(ctx context.Context, v resume.Version) error {
	content, err := resumejson.Marshal(v.Content())
	if err != nil {
		return err
	}

	// $1, $2... are parameters: pgx sends the values separately from the SQL,
	// which prevents SQL injection.
	err = asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO resume_versions (owner_id, number, content, created_at) VALUES ($1, $2, $3, $4)`,
			ownerID, v.Number(), content, v.CreatedAt(),
		)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return resume.ErrVersionConflict
	}
	if err != nil {
		return fmt.Errorf("saving resume version %d: %w", v.Number(), err)
	}
	return nil
}

// Compile-time check that the type satisfies the port.
var _ resume.Repository = (*ResumeRepository)(nil)
