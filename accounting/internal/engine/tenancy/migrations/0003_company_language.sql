-- +goose Up
-- Companies are multilingual: language is a per-company attribute that drives
-- the UI language ("账户为多语言"). Default is Chinese ('zh'); users can switch
-- to English ('en').
ALTER TABLE tenancy.companies
    ADD COLUMN language TEXT NOT NULL DEFAULT 'zh';

ALTER TABLE tenancy.companies
    ADD CONSTRAINT ck_tenancy_companies_language
    CHECK (language IN ('zh', 'en'));

-- +goose Down
ALTER TABLE tenancy.companies DROP CONSTRAINT IF EXISTS ck_tenancy_companies_language;
ALTER TABLE tenancy.companies DROP COLUMN IF EXISTS language;