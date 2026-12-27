package auth

import _ "embed"

//go:embed migrations/001_init.sql
var MigrationSQL string
