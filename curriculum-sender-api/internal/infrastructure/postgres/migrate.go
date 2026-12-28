// Package postgres has the adapters that talk to PostgreSQL through pgx.
package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrBackupNotConfirmed: a migration rewrites existing data and nobody said
// there is a backup.
var ErrBackupNotConfirmed = errors.New("this migration changes existing data: make a backup first (see README)")

// backupMarker, as the first line of a migration, makes Migrate ask for a
// confirmed backup when the database already has data.
var backupMarker = []byte("-- requires-backup")

// Migrate applies, in name order, every *.sql file in migrations that has not
// been applied yet, recording each one in schema_migrations. Each file runs in
// its own transaction: if it fails, nothing from that file is kept.
//
// backupOf names the migration the Owner made a backup for. It is a name and
// not a yes/no so that a setting forgotten in .env does not also approve the
// next migration that needs a backup.
func Migrate(ctx context.Context, db *pgxpool.Pool, migrations fs.FS, backupOf string) error {
	_, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       text        PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`)
	if err != nil {
		return fmt.Errorf("creating schema_migrations: %w", err)
	}

	files, err := fs.Glob(migrations, "*.sql") // fs.Glob returns names sorted
	if err != nil {
		return err
	}
	for _, name := range files {
		if err := applyOnce(ctx, db, migrations, name, backupOf); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func applyOnce(ctx context.Context, db *pgxpool.Pool, migrations fs.FS, name, backupOf string) error {
	var applied bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&applied)
	if err != nil || applied {
		return err
	}

	sql, err := fs.ReadFile(migrations, path.Clean(name))
	if err != nil {
		return err
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	if bytes.HasPrefix(sql, backupMarker) && backupOf != name {
		if hasData, err := hasSavedData(ctx, tx); err != nil {
			return err
		} else if hasData {
			return ErrBackupNotConfirmed
		}
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// hasSavedData reports whether there is anything a failed migration could
// lose. Since migration 0010 every row has an Owner, and row-level security
// hides all of them from here, where nobody is identified; owners itself is
// not hidden, so it is the one to ask. Before 0010, a saved resume or a job.
func hasSavedData(ctx context.Context, tx pgx.Tx) (has bool, err error) {
	var hasOwners bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('owners') IS NOT NULL`).Scan(&hasOwners); err != nil {
		return false, err
	}
	query := `SELECT EXISTS (SELECT 1 FROM resume_versions) OR EXISTS (SELECT 1 FROM job_postings)`
	if hasOwners {
		query = `SELECT EXISTS (SELECT 1 FROM owners)`
	}
	err = tx.QueryRow(ctx, query).Scan(&has)
	return has, err
}
