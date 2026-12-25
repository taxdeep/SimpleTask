// Package migrations embeds the AI module's schema.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
