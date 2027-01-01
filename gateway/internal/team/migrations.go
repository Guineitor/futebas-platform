package team

import _ "embed"

// MigrationSQL contém o DDL idempotente do slice MVP (tabelas teams até task_occurrences).
//
//go:embed migrations/002_mvp_slice.sql
var MigrationSQL string

// PaymentMigrationSQL adiciona periodicidade de pagamento em teams e a tabela monthly_fees.
//
//go:embed migrations/003_payment_periodicity.sql
var PaymentMigrationSQL string

// Lote5MigrationSQL contém o DDL idempotente do Lote 5 (home, racha e jogos).
//
//go:embed migrations/004_lote5_home_racha_jogos.sql
var Lote5MigrationSQL string

// LedgerBaixasMigrationSQL adiciona kinds e vínculos de baixa de mensalidade/avulso em ledger_entries.
//
//go:embed migrations/005_saldo_baixas_ledger.sql
var LedgerBaixasMigrationSQL string

// MensalCutoffMigrationSQL alinha closes_at de jogos futuros mensais para starts_at.
//
//go:embed migrations/006_mensal_cutoff_lista.sql
var MensalCutoffMigrationSQL string

// MensalConfigAuditMigrationSQL adiciona config mensal individual, multi-dia e logs financeiros do Lote 6.
//
//go:embed migrations/007_mensal_config_audit.sql
var MensalConfigAuditMigrationSQL string

// Lote7UxMigrationSQL adiciona schedule_slots e flags has_ball de múltiplos portadores de bola do Lote 7.
//
//go:embed migrations/008_ux_mensal.sql
var Lote7UxMigrationSQL string
