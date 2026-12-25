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

	currencymig "citus/core/currency/migrations"
	glmig "citus/core/gl/migrations"
	identitymig "citus/core/identity/migrations"
	partiesmig "citus/core/parties/migrations"
	platformmig "citus/core/platform/migrations"
	tenancymig "citus/core/tenancy/migrations"
	apmig "citus/modules/accounting/ap/migrations"
	armig "citus/modules/accounting/ar/migrations"
	bankmig "citus/modules/accounting/bank/migrations"
	fxmig "citus/modules/accounting/fx/migrations"
	taxmig "citus/modules/accounting/tax/migrations"
	aimig "citus/modules/ai/migrations"
	intakemig "citus/modules/intake/migrations"
	payrollmig "citus/modules/payroll/migrations"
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
		{"fx_schema_migrations", fxmig.FS, "fx"},
		{"payroll_schema_migrations", payrollmig.FS, "payroll"},
		{"ai_schema_migrations", aimig.FS, "ai"}, // before intake, which hands its usage over
		{"intake_schema_migrations", intakemig.FS, "intake"},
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
