package ledger

// DDL complementar de teste equivalente à migration 007 para os objetos usados pelo ledger.
const pgTestVenueDDL = `
ALTER TABLE teams ADD COLUMN IF NOT EXISTS locked_at timestamptz NULL;
ALTER TABLE ledger_entries DROP CONSTRAINT IF EXISTS ledger_entries_kind_check;
ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
    CHECK (kind IN ('charge_payment', 'reversal', 'monthly_fee_payment', 'avulso_payment', 'venue_payment', 'transfer_in', 'transfer_out'));

CREATE TABLE IF NOT EXISTS venue_monthly_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    reference_month date NOT NULL,
    amount_cents integer NOT NULL CHECK (amount_cents > 0),
    due_date date NOT NULL,
    status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID')),
    paid_at timestamptz NULL,
    paid_by uuid NULL REFERENCES users(id),
    payment_entry_id uuid NULL REFERENCES ledger_entries(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS venue_monthly_accounts_team_month_idx
    ON venue_monthly_accounts (team_id, reference_month);
ALTER TABLE ledger_entries ADD COLUMN IF NOT EXISTS venue_monthly_account_id uuid NULL REFERENCES venue_monthly_accounts(id);

CREATE TABLE IF NOT EXISTS team_finance_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    actor_user_id uuid NULL REFERENCES users(id),
    actor_username text NOT NULL DEFAULT '',
    action text NOT NULL,
    field text NOT NULL,
    old_value text NULL,
    new_value text NULL,
    reference_month text NULL,
    applied_current_competence boolean NOT NULL DEFAULT false,
    note text NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS team_finance_logs_team_created_idx
    ON team_finance_logs (team_id, created_at DESC, id DESC);
`
