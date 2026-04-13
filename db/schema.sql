CREATE TABLE IF NOT EXISTS plans (
    id         SERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    content    TEXT NOT NULL,
    workspace  TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS builds (
    id          SERIAL PRIMARY KEY,
    plan_id     INT NOT NULL REFERENCES plans(id),
    workflow_id TEXT NOT NULL,
    run_id      TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'started',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Idempotent column additions for re-running migrate.
DO $$ BEGIN
    ALTER TABLE plans ADD COLUMN workspace TEXT NOT NULL DEFAULT '';
EXCEPTION WHEN duplicate_column THEN NULL;
END $$;
