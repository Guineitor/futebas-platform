ALTER TABLE teams ADD COLUMN IF NOT EXISTS payment_frequency text NOT NULL DEFAULT 'diaria';
ALTER TABLE teams ADD COLUMN IF NOT EXISTS payment_due_day integer;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_payment_frequency_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_payment_frequency_check CHECK (payment_frequency IN ('diaria', 'mensal'));
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_payment_due_day_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_payment_due_day_check CHECK (payment_due_day IS NULL OR (payment_due_day BETWEEN 1 AND 28));
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_monthly_due_day_required' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_monthly_due_day_required CHECK (payment_frequency <> 'mensal' OR payment_due_day IS NOT NULL);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS monthly_fees (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    reference_month date NOT NULL,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount_cents integer NOT NULL CHECK (amount_cents >= 0),
    status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID')),
    paid_at timestamptz NULL,
    paid_by uuid NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS monthly_fees_team_month_user_idx ON monthly_fees (team_id, reference_month, user_id);
CREATE INDEX IF NOT EXISTS monthly_fees_team_month_status_idx ON monthly_fees (team_id, reference_month, status);
