-- +goose Up
-- Rules can be seen and changed (v0.36). source says where one comes from:
-- a line approved in smart entry, a person on the merchants page, or what was
-- booked by hand before.
ALTER TABLE intake.rules
    ADD COLUMN source TEXT NOT NULL DEFAULT 'approved' CHECK (source IN ('approved', 'manual', 'books'));

-- Other spellings of a merchant: a line whose name is alias follows the rules
-- of merchant. merchant is never itself an alias.
CREATE TABLE intake.merchant_names (
    company_id UUID NOT NULL,
    alias      TEXT NOT NULL,
    merchant   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    PRIMARY KEY (company_id, alias),
    CHECK (alias <> merchant)
);
CREATE INDEX ix_intake_merchant_names ON intake.merchant_names (company_id, merchant);

ALTER TABLE intake.merchant_names ENABLE ROW LEVEL SECURITY;
ALTER TABLE intake.merchant_names FORCE  ROW LEVEL SECURITY;
CREATE POLICY "rls_intake_merchant_names" ON intake.merchant_names
    USING      (company_id = current_setting('app.company_id')::UUID)
    WITH CHECK (company_id = current_setting('app.company_id')::UUID);

-- +goose Down
DROP TABLE intake.merchant_names;
ALTER TABLE intake.rules DROP COLUMN source;
