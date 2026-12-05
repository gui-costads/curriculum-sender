// Package migrations embeds the SQL migration files into the binary, so a
// self-hosted install is a single executable that creates its own tables.
//
// Files are applied in name order and must never be edited after being
// committed: to change the schema, add a new NNNN_description.sql file.
package migrations

import "embed"

// FS holds every *.sql file in this directory. The go:embed directive below
// is read by the compiler, which copies the files into the program.
//
//go:embed *.sql
var FS embed.FS
