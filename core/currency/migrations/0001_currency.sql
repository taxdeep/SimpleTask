-- +goose Up
-- currency schema: currency table and append-only exchange rates (ADR 2.10,
-- D15). Rate storage and lookup belong to the engine because posting depends on
-- them; the fx functional module only automates fetching and period-end
-- revaluation.

CREATE SCHEMA IF NOT EXISTS currency;

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE currency_rate_type AS ENUM ('spot','closing','average');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

-- ── Currencies ──────────────────────────────────────────────────────────────
-- minor_places drives rounding (0 for JPY, 2 for CAD/USD). The base currency of
-- a company is fixed once the first entry is posted (ADR 2.10).
CREATE TABLE currency.currencies (
    id           TEXT PRIMARY KEY,        -- ISO 4217 code, e.g. "CAD"
    name         TEXT NOT NULL,
    minor_places SMALLINT NOT NULL DEFAULT 2,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE
);

-- ── Exchange rates: append-only (ADR 2.10) ─────────────────────────────────
-- Only one direction is stored: 1 foreign unit = rate base units. No reciprocal
-- rows. Corrections insert a later recorded_at row; old rows are never edited.
-- rate is NUMERIC(20,10).
CREATE TABLE currency.rates (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id    UUID NOT NULL,
    foreign_cur   TEXT NOT NULL,
    base_cur      TEXT NOT NULL,
    rate_type     currency_rate_type NOT NULL DEFAULT 'spot',
    effective_date DATE NOT NULL,
    rate          NUMERIC(20,10) NOT NULL,
    source        TEXT NOT NULL DEFAULT 'manual',
    recorded_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    recorded_by   UUID,
    version       BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_currency_rates_pos CHECK (rate > 0),
    CONSTRAINT fk_currency_rates_foreign FOREIGN KEY (foreign_cur) REFERENCES currency.currencies (id),
    CONSTRAINT fk_currency_rates_base    FOREIGN KEY (base_cur)    REFERENCES currency.currencies (id)
);

-- Lookup pattern: most recent rate with effective_date <= on.
CREATE INDEX ix_currency_rates_lookup
    ON currency.rates (company_id, foreign_cur, base_cur, rate_type, effective_date DESC);

-- ── RLS ─────────────────────────────────────────────────────────────────────
-- +goose StatementBegin
DO $$
BEGIN
    ALTER TABLE currency.rates ENABLE ROW LEVEL SECURITY;
    ALTER TABLE currency.rates FORCE  ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS "rls_currency_rates" ON currency.rates;
    CREATE POLICY "rls_currency_rates" ON currency.rates
        USING      (company_id = current_setting('app.company_id')::UUID)
        WITH CHECK (company_id = current_setting('app.company_id')::UUID);
END $$;
-- +goose StatementEnd

-- currencies is global reference data, no RLS (no company_id column).

-- Seed common currencies (ADR 2.10: minor_places drives rounding).
INSERT INTO currency.currencies (id, name, minor_places) VALUES
    ('CAD', 'Canadian Dollar', 2),
    ('USD', 'US Dollar', 2),
    ('EUR', 'Euro', 2),
    ('GBP', 'British Pound', 2),
    ('JPY', 'Japanese Yen', 0)
ON CONFLICT (id) DO NOTHING;

-- ── Seed ISO 4217 currencies ─────────────────────────────────────────────────
INSERT INTO currency.currencies (id, name, minor_places) VALUES
  ('CAD', 'Canadian Dollar', 2),
  ('USD', 'US Dollar', 2),
  ('JPY', 'Japanese Yen', 0),
  ('EUR', 'Euro', 2),
  ('GBP', 'British Pound', 2)
ON CONFLICT (id) DO NOTHING;