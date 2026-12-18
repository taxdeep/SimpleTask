-- +goose Up
-- gl schema: chart of accounts, periods, journal, balances, counters.
-- Money is NUMERIC(20,4); rates NUMERIC(20,10). No float anywhere (ADR D2).
-- Every business table carries a non-null company_id which is the leading
-- column of every index and unique constraint (ADR 3).

CREATE SCHEMA IF NOT EXISTS gl;

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE gl_account_type AS ENUM ('asset','liability','equity','income','expense');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE gl_period_status AS ENUM ('open','locked','closed');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE gl_entry_status AS ENUM ('draft','submitted','posted');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE gl_entry_type AS ENUM ('normal','adjusting','closing','reversal','opening');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

-- ── Chart of accounts ────────────────────────────────────────────────────────
-- Tree via parent_id. Only leaf accounts with is_postable may receive postings
-- (enforced by trigger trg_gl_lines_postable). Referenced accounts are
-- deactivated (is_active=false), never deleted (ADR 2.5).
CREATE TABLE gl.accounts (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    code           TEXT NOT NULL,
    name           TEXT NOT NULL,
    type           gl_account_type NOT NULL,
    parent_id      UUID REFERENCES gl.accounts (id),
    currency       TEXT NOT NULL,                -- ISO 4217
    is_postable    BOOLEAN NOT NULL DEFAULT FALSE,
    control_module TEXT NOT NULL DEFAULT '',      -- '' unless owned by a module
    revalue        BOOLEAN NOT NULL DEFAULT FALSE,  -- period-end FX revaluation
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1
);

CREATE UNIQUE INDEX ux_gl_accounts_code  ON gl.accounts (company_id, code);
CREATE INDEX       ix_gl_accounts_parent ON gl.accounts (company_id, parent_id);

-- ── Accounting periods ───────────────────────────────────────────────────────
-- open   = normal postings
-- locked = month-end in progress; only 'adjusting' entries may post
-- closed = nothing may post (ADR 2.2)
CREATE TABLE gl.periods (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    fiscal_year INT NOT NULL,
    period_no   INT NOT NULL,
    start_date  DATE NOT NULL,
    end_date    DATE NOT NULL,
    status      gl_period_status NOT NULL DEFAULT 'open',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  UUID,
    version     BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_gl_periods_range CHECK (end_date >= start_date)
);

CREATE UNIQUE INDEX ux_gl_periods_number ON gl.periods (company_id, fiscal_year, period_no);
CREATE INDEX       ix_gl_periods_range  ON gl.periods (company_id, start_date, end_date);

-- ── Journal entries ──────────────────────────────────────────────────────────
-- Status is stored as draft/submitted/posted only. "Reversed" is NOT stored:
-- it is derived from the existence of another entry whose reverses_id points at
-- this one (ADR D7), so the immutability rule has no exception.
--
-- fiscal_year is denormalised from the period so that entry numbers can be
-- unique per (company, fiscal year) without a join (ADR 2.1).
CREATE TABLE gl.journal_entries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID NOT NULL,
    fiscal_year      INT  NOT NULL,
    entry_no         INT  NOT NULL,
    entry_date       DATE NOT NULL,
    period_id        UUID NOT NULL REFERENCES gl.periods (id),
    status           gl_entry_status NOT NULL DEFAULT 'draft',
    entry_type       gl_entry_type   NOT NULL DEFAULT 'normal',
    memo             TEXT NOT NULL DEFAULT '',
    source_module    TEXT NOT NULL DEFAULT '',    -- '' for manual entries
    source_id        TEXT NOT NULL DEFAULT '',
    idempotency_key  TEXT NOT NULL DEFAULT '',   -- '' for manual entries
    reverses_id      UUID REFERENCES gl.journal_entries (id),
    created_by       UUID,
    submitted_by     UUID,
    posted_by        UUID,
    submitted_at     TIMESTAMPTZ,
    posted_at        TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    version          BIGINT NOT NULL DEFAULT 1,
    -- an entry must carry at least its number and date
    CONSTRAINT ck_gl_entries_no CHECK (entry_no > 0)
);

-- One entry per idempotency key per company. Manual entries have no key, so the
-- uniqueness is partial: it must not treat '' as a shared value (ADR 2.1).
CREATE UNIQUE INDEX ux_gl_entries_idempotency ON gl.journal_entries (company_id, idempotency_key)
    WHERE idempotency_key <> '';

-- Entry numbers are continuous within a fiscal year. Allocated from
-- gl.entry_counters (row lock), never from a sequence, so a rolled-back
-- transaction cannot leave a gap (ADR 2.1).
CREATE UNIQUE INDEX ux_gl_entries_number ON gl.journal_entries (company_id, fiscal_year, entry_no);

-- An entry may be reversed at most once (ADR 2.1).
CREATE UNIQUE INDEX ux_gl_entries_reverses ON gl.journal_entries (reverses_id)
    WHERE reverses_id IS NOT NULL;

CREATE INDEX ix_gl_entries_period ON gl.journal_entries (company_id, period_id);
CREATE INDEX ix_gl_entries_source ON gl.journal_entries (company_id, source_module, source_id)
    WHERE source_module <> '';

-- ── Journal lines ────────────────────────────────────────────────────────────
-- debit and credit are always >= 0 and exactly one of them is non-zero
-- (ADR 2.1), enforced by CHECK constraints rather than by application code.
-- base_debit/base_credit hold the converted amounts; the rate is fixed at
-- posting time and never changes afterwards (ADR 2.3, 2.10).
CREATE TABLE gl.journal_lines (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    entry_id    UUID NOT NULL REFERENCES gl.journal_entries (id) ON DELETE RESTRICT,
    account_id  UUID NOT NULL REFERENCES gl.accounts (id),
    debit       NUMERIC(20,4) NOT NULL DEFAULT 0,
    credit      NUMERIC(20,4) NOT NULL DEFAULT 0,
    currency    TEXT NOT NULL,
    fx_rate     NUMERIC(20,10) NOT NULL DEFAULT 1,
    base_debit  NUMERIC(20,4) NOT NULL DEFAULT 0,
    base_credit NUMERIC(20,4) NOT NULL DEFAULT 0,
    contact_id  UUID,
    tax_code_id UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  UUID,
    version     BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_gl_lines_nonneg_debit  CHECK (debit  >= 0),
    CONSTRAINT ck_gl_lines_nonneg_credit CHECK (credit >= 0),
    CONSTRAINT ck_gl_lines_base_nonneg   CHECK (base_debit >= 0 AND base_credit >= 0),
    -- exactly one side is non-zero, in original currency
    CONSTRAINT ck_gl_lines_one_side CHECK (
        (debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0)
    ),
    -- ...and in base currency, so no line can be all-zero
    CONSTRAINT ck_gl_lines_base_one_side CHECK (
        (base_debit > 0 AND base_credit = 0) OR (base_debit = 0 AND base_credit > 0)
    ),
    CONSTRAINT ck_gl_lines_rate CHECK (fx_rate > 0)
);

CREATE INDEX ix_gl_lines_entry  ON gl.journal_lines (company_id, entry_id);
CREATE INDEX ix_gl_lines_detail ON gl.journal_lines (company_id, account_id, entry_id);

-- ── Balances ─────────────────────────────────────────────────────────────────
-- Updated in the same transaction as the posting (ADR "余额"). Kept per currency
-- so period-end revaluation can revalue foreign balances independently
-- (ADR 2.10 requires per-currency balances from stage 1).
CREATE TABLE gl.balances (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id   UUID NOT NULL,
    account_id   UUID NOT NULL,
    period_id    UUID NOT NULL,
    currency     TEXT NOT NULL,
    debit_total  NUMERIC(20,4) NOT NULL DEFAULT 0,
    credit_total NUMERIC(20,4) NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   UUID,
    version      BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_gl_balances_nonneg CHECK (debit_total >= 0 AND credit_total >= 0)
);

CREATE UNIQUE INDEX ux_gl_balances ON gl.balances (company_id, account_id, period_id, currency);

-- ── Entry number counter ────────────────────────────────────────────────────
-- One row per (company, fiscal year), locked FOR UPDATE during posting.
CREATE TABLE gl.entry_counters (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id   UUID NOT NULL,
    fiscal_year  INT NOT NULL,
    last_entry_no INT NOT NULL DEFAULT 0,
    version      BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_gl_counters_pos CHECK (last_entry_no >= 0)
);

CREATE UNIQUE INDEX ux_gl_entry_counters ON gl.entry_counters (company_id, fiscal_year);

-- ── Row level security ───────────────────────────────────────────────────────
-- FORCE makes the policy apply to the table owner as well (ADR 3).
--
-- current_setting('app.company_id') without the second argument raises an error
-- when the variable is not set, so a request that forgets to set it fails
-- loudly instead of silently returning an empty result set (ADR 3).
--
-- WITH CHECK covers INSERT and UPDATE in addition to SELECT.
-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'accounts','periods','journal_entries',
        'journal_lines','balances','entry_counters'
    ] LOOP
        EXECUTE format('ALTER TABLE gl.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE gl.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS "rls_%s" ON gl.%I', t, t);
        EXECUTE format(
            'CREATE POLICY "rls_%s" ON gl.%I
                USING      (company_id = current_setting(%L)::UUID)
                WITH CHECK (company_id = current_setting(%L)::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd