// Package migrations exposes the identity engine's goose migration files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS