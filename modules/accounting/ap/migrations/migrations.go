// Package migrations exposes the AP module's goose migration files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS