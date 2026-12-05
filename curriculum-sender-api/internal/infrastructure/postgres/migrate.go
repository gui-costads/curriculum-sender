// Package postgres has the adapters that talk to PostgreSQL through pgx.
package postgres

import (
	"context"
	"fmt"
	"io/fs"
	"path"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrate applies, in name order, every *.sql file in migrations that has not
// been applied yet, recording each one in schema_migrations. Each file runs in
// its own transaction: if it fails, nothing from that file is kept.
func Migrate(ctx context.Context, db *pgxpool.Pool, migrations fs.FS) error {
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
		if err := applyOnce(ctx, db, migrations, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func applyOnce(ctx context.Context, db *pgxpool.Pool, migrations fs.FS, name string) error {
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

	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
