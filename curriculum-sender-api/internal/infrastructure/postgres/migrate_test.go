//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

func TestMigrate_IsIdempotent(t *testing.T) {
	db := newTestDB(t) // already ran Migrate once
	if err := Migrate(context.Background(), db, migrations.FS); err != nil {
		t.Fatalf("second run should be a no-op, got %v", err)
	}
}
