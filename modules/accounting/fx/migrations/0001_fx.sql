-- +goose Up
-- fx (foreign exchange) module: fetch log for external rate pulls. The rates
-- themselves live in currency.rates (engine-owned, append-only, ADR 2.10/D15);
-- this table only records when and how a fetch ran so failures are diagnosable.

CREATE SCHEMA IF NOT EXISTS fx;

CREATE TABLE fx.fetch_log (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    base_cur    TEXT NOT NULL,
    fetch_date  DATE NOT NULL,          -- the date we asked the source for
    source      TEXT NOT NULL DEFAULT 'ecb',
    status      TEXT NOT NULL,          -- 'ok' | 'no_data' | 'error'
    rate_count  INT  NOT NULL DEFAULT 0,
    message     TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ix_fx_fetch_log_company
    ON fx.fetch_log (company_id, fetch_date DESC);

-- +goose StatementBegin
DO $$
BEGIN
    ALTER TABLE fx.fetch_log ENABLE ROW LEVEL SECURITY;
    ALTER TABLE fx.fetch_log FORCE  ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS "rls_fx_fetch_log" ON fx.fetch_log;
    CREATE POLICY "rls_fx_fetch_log" ON fx.fetch_log
        USING      (company_id = current_setting('app.company_id')::UUID)
        WITH CHECK (company_id = current_setting('app.company_id')::UUID);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS fx.fetch_log;
DROP SCHEMA IF EXISTS fx;
