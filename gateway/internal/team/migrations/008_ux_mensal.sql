ALTER TABLE teams ADD COLUMN IF NOT EXISTS schedule_slots jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE memberships ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;
ALTER TABLE team_externals ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;
