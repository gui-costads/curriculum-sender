//go:build integration

// Integration tests: they need a real Postgres. They only compile with the
// "integration" build tag, so `go test ./...` stays fast and DB-free:
//
//	DATABASE_URL_TEST=postgres://... go test -tags=integration ./...
package postgres

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

// newTestDB connects to DATABASE_URL_TEST, applies the migrations and empties
// the tables, so every test starts from a clean database.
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
	if _, err := db.Exec(ctx, `TRUNCATE resume_versions`); err != nil {
		t.Fatalf("truncating: %v", err)
	}
	return db
}

func sample(t *testing.T, name string) resume.Resume {
	t.Helper()
	start, _ := resume.ParseYearMonth("2022-01")
	return resume.Resume{
		Name:   name,
		Skills: []string{"Go", "PostgreSQL"},
		Experiences: []resume.Experience{{
			Company: "Analytical Engines", Role: "Backend Developer",
			Period:     resume.Period{Start: start},
			Highlights: []string{"Built the API"},
		}},
	}
}

// Postgres stores timestamps with microsecond precision.
var savedAt = time.Date(2026, 12, 5, 10, 30, 15, 123456000, time.UTC)

func TestMigrate_IsIdempotent(t *testing.T) {
	db := newTestDB(t)
	if err := Migrate(context.Background(), db, migrations.FS); err != nil {
		t.Fatalf("second run should be a no-op, got %v", err)
	}
}

func TestResumeRepository_LatestWhenEmpty(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))

	if _, err := repo.Latest(context.Background()); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestResumeRepository_SaveAndLatest(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))
	ctx := context.Background()

	v1, _ := resume.FirstVersion(sample(t, "Ada"), savedAt)
	v2, _ := v1.Next(sample(t, "Ada King"), savedAt.Add(time.Hour))
	for _, v := range []resume.Version{v1, v2} {
		if err := repo.Save(ctx, v); err != nil {
			t.Fatalf("saving version %d: %v", v.Number(), err)
		}
	}

	got, err := repo.Latest(ctx)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if got.Number() != 2 || !got.CreatedAt().Equal(v2.CreatedAt()) {
		t.Errorf("got version %d at %v, want 2 at %v", got.Number(), got.CreatedAt(), v2.CreatedAt())
	}
	if !reflect.DeepEqual(got.Content(), v2.Content()) {
		t.Errorf("content changed in the database:\n got  %+v\n want %+v", got.Content(), v2.Content())
	}
}

func TestResumeRepository_DuplicateNumberIsConflict(t *testing.T) {
	repo := NewResumeRepository(newTestDB(t))
	ctx := context.Background()
	v1, _ := resume.FirstVersion(sample(t, "Ada"), savedAt)

	if err := repo.Save(ctx, v1); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := repo.Save(ctx, v1); !errors.Is(err, resume.ErrVersionConflict) {
		t.Errorf("error = %v, want ErrVersionConflict", err)
	}
}
