CREATE TABLE IF NOT EXISTS teams (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('racha_ancora', 'coletivo')),
    weekday text NOT NULL DEFAULT '',
    start_time text NOT NULL DEFAULT '',
    venue_name text NOT NULL DEFAULT '',
    rent_amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (rent_amount_cents >= 0),
    welcome_text text NOT NULL DEFAULT '',
    invite_code text UNIQUE NOT NULL,
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS memberships (
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('presidente', 'tesoureira', 'membro')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE IF NOT EXISTS game_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    starts_at timestamptz NOT NULL,
    closes_at timestamptz NOT NULL,
    venue_name text NOT NULL DEFAULT '',
    rent_amount_cents BIGINT NOT NULL CHECK (rent_amount_cents >= 0),
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS game_rsvps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE,
    guest_name text NULL,
    status text NOT NULL CHECK (status IN ('confirmed', 'declined')),
    is_first_time boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((user_id IS NULL) <> (guest_name IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_game_user_idx
    ON game_rsvps (game_id, user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_game_guest_lower_idx
    ON game_rsvps (game_id, lower(guest_name)) WHERE guest_name IS NOT NULL;

CREATE TABLE IF NOT EXISTS charges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    rsvp_id uuid NOT NULL REFERENCES game_rsvps(id) ON DELETE CASCADE,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID', 'VOID')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (game_id, rsvp_id)
);

CREATE TABLE IF NOT EXISTS ledger_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    charge_id uuid NULL REFERENCES charges(id),
    reverses_entry_id uuid NULL REFERENCES ledger_entries(id),
    kind text NOT NULL CHECK (kind IN ('charge_payment', 'reversal')),
    signed_amount_cents BIGINT NOT NULL CHECK (signed_amount_cents <> 0),
    note text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS ledger_entries_charge_payment_idx
    ON ledger_entries (charge_id) WHERE kind = 'charge_payment';
CREATE UNIQUE INDEX IF NOT EXISTS ledger_entries_reversal_idx
    ON ledger_entries (reverses_entry_id) WHERE kind = 'reversal';

CREATE TABLE IF NOT EXISTS task_occurrences (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('bola', 'coletes', 'pagar_aluguel', 'levar_caixa', 'sumula')),
    assignee_id uuid NULL REFERENCES users(id),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'confirmed')),
    due_date date NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (game_id, kind)
);
