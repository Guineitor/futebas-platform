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
