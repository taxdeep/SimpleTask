-- +goose Up
-- AI (v0.35): the models the server may use, which one serves which purpose,
-- and per company whether AI is on, how much it may use and what it used.
CREATE SCHEMA IF NOT EXISTS ai;

-- The first three tables are the server's, kept by system administrators.
CREATE TABLE ai.providers (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL CHECK (name <> ''),
    base_url   TEXT NOT NULL CHECK (base_url <> ''),
    key_sealed BYTEA,                      -- core/fieldcrypt; NULL = none
    key_last4  TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by UUID
);
CREATE UNIQUE INDEX ux_ai_providers_name ON ai.providers (lower(name));

CREATE TABLE ai.models (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES ai.providers (id) ON DELETE CASCADE,
    name        TEXT NOT NULL CHECK (name <> ''),  -- as the provider calls it
    vision      BOOLEAN,                           -- NULL until tested
    -- US dollars per million tokens, to estimate the cost; NULL = not known.
    price_in    NUMERIC(12,4) CHECK (price_in >= 0),
    price_out   NUMERIC(12,4) CHECK (price_out >= 0),
    tested_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider_id, name)
);

-- Which model serves a purpose; 'default' serves those without a choice of
-- their own. A model in use cannot be deleted.
CREATE TABLE ai.purposes (
    purpose   TEXT PRIMARY KEY,
    model_id  UUID REFERENCES ai.models (id) ON DELETE RESTRICT,
    backup_id UUID REFERENCES ai.models (id) ON DELETE RESTRICT
);

CREATE TABLE ai.companies (
    company_id     UUID PRIMARY KEY,
    enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    monthly_tokens BIGINT  NOT NULL DEFAULT 2000000 CHECK (monthly_tokens >= 0),
    features_off   TEXT[]  NOT NULL DEFAULT '{}',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     UUID
);

-- One row for each question sent. What was asked and answered is not kept.
CREATE TABLE ai.usage (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id    UUID NOT NULL,
    purpose       TEXT NOT NULL,
    ref           TEXT NOT NULL DEFAULT '',
    provider      TEXT NOT NULL,
    model         TEXT NOT NULL,
    input_tokens  BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    cost_usd      NUMERIC(14,6),             -- NULL: the price is not known
    millis        BIGINT NOT NULL DEFAULT 0,
    error_code    TEXT NOT NULL DEFAULT '',
    user_id       UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_ai_usage_month ON ai.usage (company_id, created_at);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['companies', 'usage'] LOOP
        EXECUTE format('ALTER TABLE ai.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE ai.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY "rls_ai_%s" ON ai.%I
                USING      (company_id = NULLIF(current_setting(%L, true), '''')::UUID)
                WITH CHECK (company_id = NULLIF(current_setting(%L, true), '''')::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS ai CASCADE;
