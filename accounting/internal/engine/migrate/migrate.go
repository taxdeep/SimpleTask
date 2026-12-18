// Package migrate applies every engine/module's goose migrations. Each has its
// own version table, so order between them is irrelevant and a module can be
// added or removed without disturbing the others (ADR D14).
package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"

	currencymig "simpletask/accounting/internal/engine/currency/migrations"
	glmig "simpletask/accounting/internal/engine/gl/migrations"
	identitymig "simpletask/accounting/internal/engine/identity/migrations"
	platformmig "simpletask/accounting/internal/engine/platform/migrations"
	tenancymig "simpletask/accounting/internal/engine/tenancy/migrations"
	apmig "simpletask/accounting/internal/modules/ap/migrations"
	armig "simpletask/accounting/internal/modules/ar/migrations"
	bankmig "simpletask/accounting/internal/modules/bank/migrations"
	partiesmig "simpletask/accounting/internal/modules/parties/migrations"
	taxmig "simpletask/accounting/internal/modules/tax/migrations"
)

// Target is one migration set.
type Target struct {
	Table string
	FS    fs.FS
	Label string
}

// All returns the ordered list of migration sets.
func All() []Target {
	return []Target{
		{"platform_schema_migrations", platformmig.FS, "platform"},
		{"identity_schema_migrations", identitymig.FS, "identity"},
		{"tenancy_schema_migrations", tenancymig.FS, "tenancy"},
		{"gl_schema_migrations", glmig.FS, "gl"},
		{"currency_schema_migrations", currencymig.FS, "currency"},
		{"ar_schema_migrations", armig.FS, "ar"},
		{"ap_schema_migrations", apmig.FS, "ap"},
		{"tax_schema_migrations", taxmig.FS, "tax"},
		{"parties_schema_migrations", partiesmig.FS, "parties"},
		{"bank_schema_migrations", bankmig.FS, "bank"},
	}
}

// Run applies every migration set to the pool.
func Run(ctx context.Context, pool *sql.DB) error {
	for _, t := range All() {
		goose.SetTableName(t.Table)
		goose.SetBaseFS(t.FS)
		if err := goose.UpContext(ctx, pool, "."); err != nil {
			return fmt.Errorf("%s migrations: %w", t.Label, err)
		}
	}
	return nil
}