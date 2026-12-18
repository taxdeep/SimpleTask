// Package testdb gives integration tests a throwaway PostgreSQL database with
// every real migration applied (the same migrate.Run the server uses), so
// tests exercise the actual schema, RLS policies and triggers.
//
// Tests are skipped unless TEST_DATABASE_URL points at a server where the
// user may CREATE DATABASE, e.g.
//
//	TEST_DATABASE_URL="postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable" go test ./...
//
// Each call creates a uniquely named database and drops it when the test ends,
// so packages can run in parallel without wiping each other's schemas.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver

	"simpletask/accounting/internal/engine/migrate"
)

// Fresh returns a connection to a new, fully migrated database.
func Fresh(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("testdb: open: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	var b [6]byte
	_, _ = rand.Read(b[:])
	name := "acc_test_" + hex.EncodeToString(b[:])
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+name); err != nil {
		t.Skipf("testdb: cannot create database (need CREATEDB): %v", err)
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("testdb: parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("testdb: open %s: %v", name, err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.ExecContext(context.Background(), `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
	})

	if err := migrate.Run(ctx, db); err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}
	return db
}
