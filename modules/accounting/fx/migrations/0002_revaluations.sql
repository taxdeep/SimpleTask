-- +goose Up
-- Period-end exchange revaluation (v0.33). One row per run, one line per
-- foreign balance as it stood when the run was posted: what was left out is
-- kept too, so a later change of the books can be told from a choice.
CREATE TABLE fx.revaluations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id        UUID NOT NULL,
    reval_date        DATE NOT NULL,
    status            TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'undone')),
    -- Gains positive, losses negative, in the base currency.
    unrealized        NUMERIC(20,4) NOT NULL DEFAULT 0,
    residual          NUMERIC(20,4) NOT NULL DEFAULT 0,
    -- NULL when there was no difference to post.
    entry_id          UUID,   -- the revaluation, on reval_date
    reversal_entry_id UUID,   -- its opposite, on the next day
    residual_entry_id UUID,   -- base leftovers of emptied accounts; not reversed
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by        UUID,
    undone_at         TIMESTAMPTZ,
    undone_by         UUID
);
CREATE UNIQUE INDEX ux_fx_revaluations_active ON fx.revaluations (company_id, reval_date) WHERE status = 'active';
CREATE INDEX ix_fx_revaluations_date ON fx.revaluations (company_id, reval_date DESC);

CREATE TABLE fx.revaluation_lines (
    revaluation_id UUID NOT NULL REFERENCES fx.revaluations (id),
    company_id     UUID NOT NULL,
    position       INT NOT NULL,
    scope          TEXT NOT NULL CHECK (scope IN ('account', 'ar', 'ap')),
    account_id     UUID NOT NULL,
    currency       TEXT NOT NULL,
    included       BOOLEAN NOT NULL,
    -- Debit positive.
    foreign_amount NUMERIC(20,4) NOT NULL,
    book_amount    NUMERIC(20,4) NOT NULL,
    new_amount     NUMERIC(20,4) NOT NULL,
    fx_rate        NUMERIC(20,10) NOT NULL,
    rate_date      DATE,           -- NULL for a rate typed in
    documents      JSONB NOT NULL DEFAULT '[]',
    PRIMARY KEY (revaluation_id, position)
);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['revaluations', 'revaluation_lines'] LOOP
        EXECUTE format('ALTER TABLE fx.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE fx.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY "rls_fx_%s" ON fx.%I
                USING      (company_id = current_setting(%L)::UUID)
                WITH CHECK (company_id = current_setting(%L)::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS fx.revaluation_lines;
DROP TABLE IF EXISTS fx.revaluations;
