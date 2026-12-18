// Package migrations exposes the platform engine's goose migration files as an
// embedded filesystem so cmd/server can apply them via goose.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS