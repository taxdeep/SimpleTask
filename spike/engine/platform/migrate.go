package platform

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"

	"github.com/pressly/goose/v3"
)

// ModuleMigrations is what a module hands the engine: its name (which is also
// its schema name) and its goose migration files.
type ModuleMigrations struct {
	Name string
	FS   fs.FS
}

var schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Migrate applies one module's migrations. The engine creates the module's
// schema first, because goose creates its version table before running the
// first migration and that table lives inside the module's schema. Each module
// therefore has an independent version history.
//
// db must be connected as the migration role (the owner of all objects).
func Migrate(ctx context.Context, db *sql.DB, appRole string, m ModuleMigrations) (applied int, err error) {
	if !schemaName.MatchString(m.Name) || !schemaName.MatchString(appRole) {
		return 0, fmt.Errorf("invalid module or role name: %q, %q", m.Name, appRole)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s`, m.Name)); err != nil {
		return 0, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`GRANT USAGE ON SCHEMA %s TO %s`, m.Name, appRole)); err != nil {
		return 0, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, m.FS,
		goose.WithTableName(m.Name+".goose_db_version"),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return 0, err
	}
	results, err := p.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("module %s: %w", m.Name, err)
	}
	return len(results), nil
}
