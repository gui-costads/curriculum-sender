//go:build integration

package postgres

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

const ownersMigration = "0010_owners.sql"

func TestMigrate_IsIdempotent(t *testing.T) {
	db := newTestDB(t) // already ran Migrate once
	if err := Migrate(context.Background(), db, migrations.FS, ""); err != nil {
		t.Fatalf("second run should be a no-op, got %v", err)
	}
}

// oldDB is a separate schema of the test database as it was before Owners
// existed (migrations up to 0009).
func oldDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	newTestDB(t) // validates DATABASE_URL_TEST
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL_TEST"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "before_owners"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec(ctx, `DROP SCHEMA IF EXISTS before_owners CASCADE`)
		db.Close()
	})
	if _, err := db.Exec(ctx, `DROP SCHEMA IF EXISTS before_owners CASCADE; CREATE SCHEMA before_owners`); err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrations.FS, "*.sql")
	for _, name := range names {
		if name < ownersMigration {
			data, _ := fs.ReadFile(migrations.FS, name)
			old[name] = &fstest.MapFile{Data: data}
		}
	}
	if err := Migrate(ctx, db, old, ""); err != nil {
		t.Fatalf("migrating to the old schema: %v", err)
	}
	return db
}

const oldRows = `
INSERT INTO resume_versions VALUES (1, '{"name":"Ada","education":[{"institution":"MIT"}]}', now()), (2, '{"name":"Ada","education":[{"institution":"MIT"}]}', now());
INSERT INTO job_postings VALUES ('6f1c3e1a-0000-4000-8000-000000000001', 'https://x.example/1', 'Dev', 'Acme', now());
INSERT INTO tailored_resumes (id, job_posting_id, resume_version, job_description, content, created_at)
  VALUES ('6f1c3e1a-0000-4000-8000-000000000002', '6f1c3e1a-0000-4000-8000-000000000001', 1, 'text', '{}', now());
INSERT INTO cover_letters (id, tailored_resume_id, content, created_at)
  VALUES ('6f1c3e1a-0000-4000-8000-000000000003', '6f1c3e1a-0000-4000-8000-000000000002', '{}', now());
INSERT INTO coverage_ignored_terms VALUES ('Acme');
INSERT INTO import_usages (created_at, usage_model, input_tokens, output_tokens) VALUES (now(), 'm', 1, 1);
INSERT INTO chat_usages (created_at, usage_model, input_tokens, output_tokens) VALUES (now(), 'm', 1, 1);
INSERT INTO question_usages (created_at, usage_model, input_tokens, output_tokens) VALUES (now(), 'm', 1, 1);`

// Existing data must not be migrated just because the API started: the
// Owner confirms the backup by naming the migration.
func TestMigrate_OldDataWaitsForTheBackup(t *testing.T) {
	db := oldDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, oldRows); err != nil {
		t.Fatalf("inserting old rows: %v", err)
	}

	for _, confirmed := range []string{"", "true", "0009_add_guidance.sql"} {
		if err := Migrate(ctx, db, migrations.FS, confirmed); !errors.Is(err, ErrBackupNotConfirmed) {
			t.Fatalf("confirmed %q: error = %v, want ErrBackupNotConfirmed", confirmed, err)
		}
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT to_regclass('owners') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("the refused migration changed the database (owners exists: %v, %v)", exists, err)
	}

	if err := Migrate(ctx, db, migrations.FS, ownersMigration); err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	id, err := NewAccountRepository(db).UnclaimedOwner(ctx)
	if err != nil {
		t.Fatalf("the first Owner: %v", err)
	}
	for table, want := range map[string]int{
		"resume_versions": 2, "job_postings": 1, "tailored_resumes": 1, "cover_letters": 1,
		"coverage_ignored_terms": 1, "import_usages": 1, "chat_usages": 1, "question_usages": 1,
	} {
		var got int
		err := asOwner(owner.NewContext(ctx, id), db, func(tx pgx.Tx, _ string) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&got)
		})
		if err != nil || got != want {
			t.Errorf("%s: the first Owner has %d rows, %v; want %d", table, got, err, want)
		}
	}
}

// A new installation has nothing to lose: no confirmation needed.
func TestMigrate_EmptyDatabaseNeedsNoBackup(t *testing.T) {
	db := oldDB(t)
	if err := Migrate(context.Background(), db, migrations.FS, ""); err != nil {
		t.Errorf("Migrate: %v", err)
	}
}

// Since 0010 row-level security hides every row from a query without an
// Owner, and Migrate has none: the data must still be noticed.
func TestMigrate_OwnedDataWaitsForTheBackup(t *testing.T) {
	db := oldDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, oldRows); err != nil {
		t.Fatalf("inserting old rows: %v", err)
	}
	if err := Migrate(ctx, db, migrations.FS, ownersMigration); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	const name = "9999_rewrite.sql"
	next := fstest.MapFS{name: &fstest.MapFile{Data: []byte("-- requires-backup\nSELECT 1;")}}
	if err := Migrate(ctx, db, next, ownersMigration); !errors.Is(err, ErrBackupNotConfirmed) {
		t.Fatalf("error = %v, want ErrBackupNotConfirmed", err)
	}
	if err := Migrate(ctx, db, next, name); err != nil {
		t.Errorf("confirmed: %v", err)
	}
}
