-- +goose Up
CREATE TABLE ar.invoices (
    id               uuid PRIMARY KEY,
    company_id       uuid NOT NULL REFERENCES tenancy.companies (id),
    number           text NOT NULL,
    invoice_date     date NOT NULL,
    amount           numeric(20, 4) NOT NULL CHECK (amount > 0),
    status           text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted')),
    -- Cross-module reference: an id only, no foreign key into gl (ADR D6).
    journal_entry_id uuid,
    UNIQUE (company_id, number)
);

ALTER TABLE ar.invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY company_isolation ON ar.invoices
    USING (company_id = platform.current_company())
    WITH CHECK (company_id = platform.current_company());

GRANT SELECT, INSERT, UPDATE, DELETE ON ar.invoices TO app_user;

-- +goose Down
DROP TABLE ar.invoices;
