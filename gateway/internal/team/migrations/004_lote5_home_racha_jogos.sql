ALTER TABLE teams ADD COLUMN IF NOT EXISTS valor_avulso_cents integer NOT NULL DEFAULT 0;
ALTER TABLE teams ADD COLUMN IF NOT EXISTS ball_holder_user_id uuid NULL REFERENCES users(id);
ALTER TABLE teams ADD COLUMN IF NOT EXISTS ball_holder_external_id uuid NULL;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_valor_avulso_cents_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_valor_avulso_cents_check CHECK (valor_avulso_cents >= 0);
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_ball_holder_max_one_check' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_ball_holder_max_one_check CHECK ((ball_holder_user_id IS NOT NULL)::int + (ball_holder_external_id IS NOT NULL)::int <= 1);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS team_externals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    nickname text NOT NULL,
    active boolean NOT NULL DEFAULT true,
    created_by uuid NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS team_externals_active_nickname_idx ON team_externals (team_id, lower(nickname)) WHERE active;
CREATE INDEX IF NOT EXISTS team_externals_team_active_idx ON team_externals (team_id) WHERE active;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'teams_ball_holder_external_id_fkey' AND conrelid = 'teams'::regclass) THEN
        ALTER TABLE teams ADD CONSTRAINT teams_ball_holder_external_id_fkey FOREIGN KEY (ball_holder_external_id) REFERENCES team_externals(id);
    END IF;
END $$;

ALTER TABLE game_rsvps ADD COLUMN IF NOT EXISTS external_participant_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_game_external_idx ON game_rsvps (game_id, external_participant_id) WHERE external_participant_id IS NOT NULL;

ALTER TABLE monthly_fees ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE monthly_fees ADD COLUMN IF NOT EXISTS external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'monthly_fees_user_or_external_xor_check' AND conrelid = 'monthly_fees'::regclass) THEN
        ALTER TABLE monthly_fees ADD CONSTRAINT monthly_fees_user_or_external_xor_check CHECK (((user_id IS NOT NULL) AND (external_id IS NULL)) OR ((user_id IS NULL) AND (external_id IS NOT NULL)));
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS monthly_fees_team_month_external_idx ON monthly_fees (team_id, reference_month, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS game_avulsos (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    name text NOT NULL,
    is_first_time boolean NOT NULL DEFAULT false,
    amount_cents integer NOT NULL CHECK (amount_cents >= 0),
    status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID')),
    paid_at timestamptz NULL,
    paid_by uuid NULL REFERENCES users(id),
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS game_avulsos_game_lower_name_idx ON game_avulsos (game_id, lower(name));
CREATE INDEX IF NOT EXISTS game_avulsos_game_idx ON game_avulsos (game_id);

CREATE TABLE IF NOT EXISTS payment_task_settlements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    reference_month date NULL,
    game_id uuid NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    target_user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE,
    target_external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE,
    task_key text NOT NULL CHECK (task_key IN ('lavar_coletes', 'costurar_coletes', 'levar_bola', 'sumula_caixa', 'outros')),
    task_label text NOT NULL,
    note text NOT NULL DEFAULT '',
    confirmed_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'payment_task_settlements_period_xor_check' AND conrelid = 'payment_task_settlements'::regclass) THEN
        ALTER TABLE payment_task_settlements ADD CONSTRAINT payment_task_settlements_period_xor_check CHECK ((reference_month IS NOT NULL)::int + (game_id IS NOT NULL)::int = 1);
    END IF;
END $$;

DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'payment_task_settlements_target_xor_check' AND conrelid = 'payment_task_settlements'::regclass) THEN
        ALTER TABLE payment_task_settlements ADD CONSTRAINT payment_task_settlements_target_xor_check CHECK ((target_user_id IS NOT NULL)::int + (target_external_id IS NOT NULL)::int = 1);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS payment_task_settlements_month_user_idx ON payment_task_settlements (team_id, reference_month, target_user_id) WHERE game_id IS NULL AND target_user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS payment_task_settlements_month_external_idx ON payment_task_settlements (team_id, reference_month, target_external_id) WHERE game_id IS NULL AND target_external_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS payment_task_settlements_game_user_idx ON payment_task_settlements (game_id, target_user_id) WHERE reference_month IS NULL AND target_user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS payment_task_settlements_game_external_idx ON payment_task_settlements (game_id, target_external_id) WHERE reference_month IS NULL AND target_external_id IS NOT NULL;
