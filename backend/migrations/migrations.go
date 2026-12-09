// Package migrations embeds the SQL schema migrations that are applied at startup.
package migrations

import "embed"

// FS holds the migration files, named NNNN_name.sql and applied in name order.
//
//go:embed *.sql
var FS embed.FS
