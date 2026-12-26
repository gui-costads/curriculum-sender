//go:build integration

package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

// testOwner is the Owner the repository tests act as; otherOwner is someone
// else on the same installation, who must never see testOwner's data.
const (
	testOwner  = owner.ID("6f1c3e1a-0000-4000-8000-00000000000a")
	otherOwner = owner.ID("6f1c3e1a-0000-4000-8000-00000000000b")
)

func asTestOwner() context.Context  { return owner.NewContext(context.Background(), testOwner) }
func asOtherOwner() context.Context { return owner.NewContext(context.Background(), otherOwner) }

// newTestDB connects to DATABASE_URL_TEST, applies the migrations, empties
// every table and creates the two Owners, so each test starts from a clean
// database. Shared by all repository tests of this package.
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

	if err := Migrate(ctx, db, migrations.FS, ""); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	if _, err := db.Exec(ctx, `TRUNCATE owners CASCADE`); err != nil {
		t.Fatalf("truncating: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO owners (id, created_at) VALUES ($1, now()), ($2, now())`, string(testOwner), string(otherOwner)); err != nil {
		t.Fatalf("creating the owners: %v", err)
	}
	return db
}
