-- ============================================================
-- Billing Engine Database Schema
-- ============================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ─── Loans ───────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS loans (
    id              TEXT        PRIMARY KEY,
    borrower_name   TEXT        NOT NULL,
    principal       NUMERIC     NOT NULL,
    interest_rate   NUMERIC     NOT NULL,
    total_amount    NUMERIC     NOT NULL,
    weekly_payment  NUMERIC     NOT NULL,
    total_weeks     INT         NOT NULL DEFAULT 50,
    status          TEXT        NOT NULL DEFAULT 'ACTIVE',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ─── Billing Schedules ───────────────────────────────────────
-- One row per week per loan. Tracks whether that week's
-- installment has been paid.
CREATE TABLE IF NOT EXISTS billing_schedules (
    id          TEXT        PRIMARY KEY,
    loan_id     TEXT        NOT NULL REFERENCES loans(id) ON DELETE CASCADE,
    week_number INT         NOT NULL,
    due_date    TIMESTAMPTZ NOT NULL,
    amount_due  NUMERIC     NOT NULL,
    amount_paid NUMERIC     NOT NULL DEFAULT 0,
    is_paid     BOOLEAN     NOT NULL DEFAULT FALSE,
    paid_at     TIMESTAMPTZ,
    UNIQUE (loan_id, week_number)
);

CREATE INDEX IF NOT EXISTS idx_schedules_loan_id  ON billing_schedules (loan_id);
CREATE INDEX IF NOT EXISTS idx_schedules_is_paid  ON billing_schedules (loan_id, is_paid);

-- ─── Payments ────────────────────────────────────────────────
-- Audit log of every payment made against a schedule entry.
CREATE TABLE IF NOT EXISTS payments (
    id          TEXT        PRIMARY KEY,
    loan_id     TEXT        NOT NULL REFERENCES loans(id) ON DELETE CASCADE,
    schedule_id TEXT        NOT NULL REFERENCES billing_schedules(id),
    amount      NUMERIC     NOT NULL,
    paid_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payments_loan_id ON payments (loan_id);
