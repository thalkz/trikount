package migrations

import "embed"

// FS holds all SQLite migration scripts compiled into the binary.
//
//go:embed *.sql
var FS embed.FS
