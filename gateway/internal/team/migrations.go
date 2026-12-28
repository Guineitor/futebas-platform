package team

import _ "embed"

// MigrationSQL contém o DDL idempotente do slice MVP (tabelas teams até task_occurrences).
//
//go:embed migrations/002_mvp_slice.sql
var MigrationSQL string
