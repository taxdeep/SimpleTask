-- +goose Up
-- Company profile: legal name is already stored; add postal address, tax id and
-- the set of currencies the books may transact in. These are company-wide
-- attributes so every member sees the same configuration. Allowed currencies
-- are kept as a comma-separated list of ISO 4217 codes (e.g. 'CAD,USD,CNY') to
-- avoid a schema dependency; parsing and validation live in the tenancy service.
ALTER TABLE tenancy.companies
    ADD COLUMN address            TEXT NOT NULL DEFAULT '',
    ADD COLUMN tax_id             TEXT NOT NULL DEFAULT '',
    ADD COLUMN allowed_currencies TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE tenancy.companies
    DROP COLUMN IF EXISTS allowed_currencies,
    DROP COLUMN IF EXISTS tax_id,
    DROP COLUMN IF EXISTS address;
