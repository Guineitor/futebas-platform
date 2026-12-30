-- CORR1-GO: crédito no caixa (ledger_entries) por baixa de mensalidade e avulso.
-- Idempotente: executada a cada boot após 002/003/004.

DO $$
DECLARE
    kind_constraint text;
BEGIN
    SELECT conname INTO kind_constraint
    FROM pg_constraint
    WHERE conrelid = 'ledger_entries'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) ILIKE '%kind%'
      AND pg_get_constraintdef(oid) ILIKE '%charge_payment%'
      AND pg_get_constraintdef(oid) NOT ILIKE '%monthly_fee_payment%'
    ORDER BY conname
    LIMIT 1;

    IF kind_constraint IS NOT NULL THEN
        EXECUTE format('ALTER TABLE ledger_entries DROP CONSTRAINT %I', kind_constraint);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'ledger_entries'::regclass
          AND conname = 'ledger_entries_kind_check'
    ) THEN
        ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
            CHECK (kind IN ('charge_payment', 'reversal', 'monthly_fee_payment', 'avulso_payment'));
    END IF;
END $$;

ALTER TABLE ledger_entries ADD COLUMN IF NOT EXISTS monthly_fee_id uuid NULL REFERENCES monthly_fees(id);
ALTER TABLE ledger_entries ADD COLUMN IF NOT EXISTS game_avulso_id uuid NULL REFERENCES game_avulsos(id);

CREATE UNIQUE INDEX IF NOT EXISTS ledger_entries_monthly_fee_payment_idx
    ON ledger_entries (monthly_fee_id) WHERE kind = 'monthly_fee_payment';
CREATE UNIQUE INDEX IF NOT EXISTS ledger_entries_game_avulso_payment_idx
    ON ledger_entries (game_avulso_id) WHERE kind = 'avulso_payment';
