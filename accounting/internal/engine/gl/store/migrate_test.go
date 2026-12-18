package gl_store_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"

	glmig "simpletask/accounting/internal/engine/gl/migrations"
)

// migrateGL applies the real gl goose migrations (schema + triggers) to a
// disposable schema. It uses goose with a dedicated version table.
func migrateGL(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	// Reset so re-runs are deterministic. Drop the goose version table too,
	// otherwise goose sees "already at version 2" and skips the DDL, leaving
	// an empty gl schema.
	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS gl CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations;
		CREATE SCHEMA gl;`); err != nil {
		t.Fatalf("reset gl schema: %v", err)
	}
	goose.SetTableName("gl_schema_migrations")
	goose.SetBaseFS(glmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("apply gl migrations: %v", err)
	}
}

func envSkip(t *testing.T) {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
}