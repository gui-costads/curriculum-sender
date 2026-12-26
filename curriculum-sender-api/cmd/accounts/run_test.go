//go:build integration

package main

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

// The real command against PostgreSQL, in a schema of its own: other
// packages' tests use the same database at the same time.
func TestRun(t *testing.T) {
	const schema = "accounts_command"
	u, err := url.Parse(os.Getenv("DATABASE_URL_TEST"))
	if err != nil || u.Host == "" {
		t.Fatal("DATABASE_URL_TEST is not set")
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	t.Setenv("DATABASE_URL", u.String())
	t.Setenv("PUBLIC_URL", "")

	ctx := context.Background()
	db, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
		db.Close()
	})
	if _, err := db.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE; CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}

	err = run([]string{"invite", "ada@example.com"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(explain(err), "Inicie a API uma vez") {
		t.Errorf("before the migrations: %v", err)
	}
	if err := postgres.Migrate(ctx, db, migrations.FS, ""); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"invite", "ada@example.com"}, &out); err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(out.String(), "http://localhost:8080/convite#")
	token := strings.TrimSpace(rest)
	if !found || len(token) != 43 {
		t.Fatalf("output = %q", out.String())
	}
	var stored string
	if err := db.QueryRow(ctx, `SELECT row_to_json(i)::text FROM invitations i`).Scan(&stored); err != nil || strings.Contains(stored, token) {
		t.Errorf("the token must not be stored: %v", err)
	}
	if err := run([]string{"disable", "ada@example.com"}, &out); err == nil || !strings.Contains(explain(err), "não existe conta") {
		t.Errorf("disable without an account: %v", err)
	}
}
