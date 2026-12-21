-- +goose Up
-- Business line phase BL-2 (docs/ui-design/business-lines/BL-01 §2.5, §2.6,
-- §2.11): void fields, credit notes with their own allocations to invoices,
-- and the per-company AR settings.

ALTER TABLE ar.invoices
    ADD COLUMN void_reason   TEXT NOT NULL DEFAULT '',
    ADD COLUMN voided_at     TIMESTAMPTZ,
    ADD COLUMN voided_by     UUID,
    ADD COLUMN void_entry_id UUID;
ALTER TABLE ar.payments
    ADD COLUMN void_reason   TEXT NOT NULL DEFAULT '',
    ADD COLUMN voided_at     TIMESTAMPTZ,
    ADD COLUMN voided_by     UUID,
    ADD COLUMN void_entry_id UUID;

-- Credit notes: debit income (+ output tax), credit AR control. A credit is
-- allocated to invoices like a receipt (ar.credit_allocations).
CREATE TABLE ar.credits (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID NOT NULL,
    credit_no       TEXT NOT NULL,
    contact_id      UUID,
    currency        TEXT NOT NULL,
    issue_date      DATE NOT NULL,
    status          TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'void')),
    reference       TEXT NOT NULL DEFAULT '',
    memo            TEXT NOT NULL DEFAULT '',
    source_type     TEXT,                    -- 'invoice' when issued against one
    source_id       UUID,
    subtotal        NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_total       NUMERIC(19,4) NOT NULL DEFAULT 0,
    total           NUMERIC(19,4) NOT NULL DEFAULT 0 CHECK (total > 0),
    gl_entry_id     UUID,
    idempotency_key TEXT,
    void_reason     TEXT NOT NULL DEFAULT '',
    voided_at       TIMESTAMPTZ,
    voided_by       UUID,
    void_entry_id   UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by      UUID,
    version         BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_ar_credits_no UNIQUE (company_id, credit_no),
    CONSTRAINT ux_ar_credits_idem UNIQUE (company_id, idempotency_key)
);
CREATE INDEX ix_ar_credits_date    ON ar.credits (company_id, issue_date);
CREATE INDEX ix_ar_credits_contact ON ar.credits (company_id, contact_id);
CREATE INDEX ix_ar_credits_source  ON ar.credits (company_id, source_id);

CREATE TABLE ar.credit_lines (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    credit_id      UUID NOT NULL REFERENCES ar.credits (id),
    company_id     UUID NOT NULL,
    account_code   TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    qty            NUMERIC(19,4) NOT NULL DEFAULT 1,
    unit_price     NUMERIC(19,4) NOT NULL DEFAULT 0,
    amount         NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_code_id    TEXT,
    tax_amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    source_line_id UUID
);
CREATE INDEX ix_ar_credit_lines_credit ON ar.credit_lines (credit_id);

CREATE TABLE ar.credit_taxes (
    credit_id  UUID NOT NULL REFERENCES ar.credits (id),
    company_id UUID NOT NULL,
    tax_code   TEXT NOT NULL,
    tax_type   TEXT NOT NULL DEFAULT '',
    amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (credit_id, tax_code)
);

CREATE TABLE ar.credit_allocations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL,
    credit_id  UUID NOT NULL REFERENCES ar.credits (id),
    invoice_id UUID NOT NULL REFERENCES ar.invoices (id),
    amount     NUMERIC(19,4) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    CONSTRAINT ux_ar_credit_alloc UNIQUE (credit_id, invoice_id)
);
CREATE INDEX ix_ar_credit_alloc_invoice ON ar.credit_allocations (company_id, invoice_id);

-- One row per company; a missing row means every default below.
CREATE TABLE ar.settings (
    company_id           UUID PRIMARY KEY,
    default_terms_days   INT  NOT NULL DEFAULT 30 CHECK (default_terms_days BETWEEN 0 AND 365),
    default_account      TEXT NOT NULL DEFAULT '4000',
    default_tax_code     TEXT NOT NULL DEFAULT '',
    default_bank_account TEXT NOT NULL DEFAULT '1000',
    quote_valid_days     INT  NOT NULL DEFAULT 30 CHECK (quote_valid_days BETWEEN 1 AND 365),
    statement_note       TEXT NOT NULL DEFAULT '',
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by           UUID,
    version              BIGINT NOT NULL DEFAULT 1
);

ALTER TABLE ar.credits ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.credits FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_taxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_taxes FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.credit_allocations FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.settings FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ar_credits" ON ar.credits
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_credit_lines" ON ar.credit_lines
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_credit_taxes" ON ar.credit_taxes
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_credit_allocations" ON ar.credit_allocations
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_settings" ON ar.settings
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE ar.settings;
DROP TABLE ar.credit_allocations;
DROP TABLE ar.credit_taxes;
DROP TABLE ar.credit_lines;
DROP TABLE ar.credits;
ALTER TABLE ar.payments
    DROP COLUMN void_entry_id, DROP COLUMN voided_by, DROP COLUMN voided_at, DROP COLUMN void_reason;
ALTER TABLE ar.invoices
    DROP COLUMN void_entry_id, DROP COLUMN voided_by, DROP COLUMN voided_at, DROP COLUMN void_reason;
