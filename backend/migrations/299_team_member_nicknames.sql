SET LOCAL lock_timeout = '5s';

ALTER TABLE team_members ADD COLUMN IF NOT EXISTS nickname VARCHAR(64) NOT NULL DEFAULT '';
