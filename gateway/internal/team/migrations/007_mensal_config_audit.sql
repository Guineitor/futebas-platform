ALTER TABLE teams ADD COLUMN IF NOT EXISTS member_monthly_fee_cents integer NULL;
ALTER TABLE teams ADD COLUMN IF NOT EXISTS expected_members integer NULL;
ALTER TABLE teams ADD COLUMN IF NOT EXISTS modality text NOT NULL DEFAULT 'society';
ALTER TABLE teams ADD COLUMN IF NOT EXISTS weekdays text[] NOT NULL DEFAULT '{}';
ALTER TABLE teams ADD COLUMN IF NOT EXISTS origin_team_id uuid NULL REFERENCES teams(id);
ALTER TABLE teams ADD COLUMN IF NOT EXISTS locked_at timestamptz NULL;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_modality_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_modality_check CHECK (modality IN ('society', 'futsal', 'varzea', 'outros'));
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_member_monthly_fee_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_member_monthly_fee_check CHECK (member_monthly_fee_cents IS NULL OR member_monthly_fee_cents > 0);
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_expected_members_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_expected_members_check CHECK (expected_members IS NULL OR expected_members >= 1);
    END IF;
END $$;

ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_payment_due_day_check;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_payment_due_day_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_payment_due_day_check CHECK (payment_due_day IS NULL OR (payment_due_day BETWEEN 1 AND 31));
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS teams_origin_team_id_unique_idx
    ON teams (origin_team_id) WHERE origin_team_id IS NOT NULL;

ALTER TABLE monthly_fees ADD COLUMN IF NOT EXISTS payment_entry_id uuid NULL REFERENCES ledger_entries(id);
UPDATE monthly_fees mf SET payment_entry_id = sub.id
FROM (
    SELECT DISTINCT ON (monthly_fee_id) id, monthly_fee_id
    FROM ledger_entries
    WHERE kind = 'monthly_fee_payment' AND monthly_fee_id IS NOT NULL
    ORDER BY monthly_fee_id, created_at DESC, id DESC
) sub
WHERE mf.id = sub.monthly_fee_id AND mf.payment_entry_id IS NULL;

DROP INDEX IF EXISTS ledger_entries_monthly_fee_payment_idx;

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
      AND pg_get_constraintdef(oid) NOT ILIKE '%venue_payment%'
    ORDER BY conname
    LIMIT 1;
    IF kind_constraint IS NOT NULL THEN
        EXECUTE format('ALTER TABLE ledger_entries DROP CONSTRAINT %I', kind_constraint);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'ledger_entries'::regclass AND conname = 'ledger_entries_kind_check'
    ) THEN
        ALTER TABLE ledger_entries ADD CONSTRAINT ledger_entries_kind_check
            CHECK (kind IN ('charge_payment', 'reversal', 'monthly_fee_payment', 'avulso_payment', 'venue_payment', 'transfer_in', 'transfer_out'));
    END IF;
END $$;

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
