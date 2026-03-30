-- ============================================================
-- Add users table and update loans to reference user_id
-- ============================================================

-- ─── Users ───────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS users (
    id         TEXT        PRIMARY KEY,
    name       TEXT        NOT NULL,
    email      TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ─── Migrate loans ───────────────────────────────────────────
-- Add user_id column referencing users
ALTER TABLE loans ADD COLUMN IF NOT EXISTS user_id TEXT REFERENCES users(id);

-- Drop old borrower_name column
ALTER TABLE loans DROP COLUMN IF EXISTS borrower_name;
