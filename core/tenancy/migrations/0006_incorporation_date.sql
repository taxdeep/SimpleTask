-- +goose Up
-- The day the company was incorporated; NULL when not recorded.
ALTER TABLE tenancy.companies ADD COLUMN incorporation_date DATE;

-- +goose Down
ALTER TABLE tenancy.companies DROP COLUMN IF EXISTS incorporation_date;
