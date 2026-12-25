// Package dbadmin embeds the migrations of the application's own database.
package dbadmin

import "embed"

// Migrations holds the SQL files applied at startup.
//
//go:embed db/migrations/*.sql
var Migrations embed.FS
