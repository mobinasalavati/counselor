// Package db holds the versioned SQL migrations (spec §11-2) embedded into the binary.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
