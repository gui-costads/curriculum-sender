//go:build integration

package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

// newTestDB connects to DATABASE_URL_TEST, applies the migrations and empties
// every table, so each test starts from a clean database. Shared by all
// repository tests of this package.
func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL_TEST")
	if url == "" {
		t.Fatal("DATABASE_URL_TEST is not set (use a separate database: tables are truncated)")
	}
	// pgx silently falls back to defaults (local socket, OS user) for a value
	// it does not recognize, which hides typos behind a confusing error.
	if !strings.HasPrefix(url, "postgres://") && !strings.HasPrefix(url, "postgresql://") {
		t.Fatal("DATABASE_URL_TEST must start with postgres:// (check .env and shell quoting)")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	t.Cleanup(db.Close)

	if err := Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	if _, err := db.Exec(ctx, `TRUNCATE tailored_resumes, resume_versions, job_postings, coverage_ignored_terms, import_usages, cover_letters, chat_usages, question_usages`); err != nil {
		t.Fatalf("truncating: %v", err)
	}
	return db
}
