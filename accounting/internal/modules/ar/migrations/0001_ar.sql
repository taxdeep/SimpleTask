-- +goose Up
-- ar schema: invoices, invoice lines, receipts (payments) and allocations.
-- The AR control account lives in gl.accounts with control_module='ar'.
-- A module posts to GL through gl.Poster (ADR D10): it never inserts gl rows.

CREATE SCHEMA IF NOT EXISTS ar;

CREATE TABLE ar.invoices (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    invoice_no     TEXT NOT NULL,
    contact_id     UUID,
    currency       TEXT NOT NULL,
    issue_date     DATE NOT NULL,
    due_date       DATE,
    status         TEXT NOT NULL DEFAULT 'posted',   -- draft|posted|void|paid
    subtotal       NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_total      NUMERIC(19,4) NOT NULL DEFAULT 0,
    total          NUMERIC(19,4) NOT NULL DEFAULT 0,
    amount_paid    NUMERIC(19,4) NOT NULL DEFAULT 0,
    gl_entry_id    UUID,                             -- the posted gl entry
    idempotency_key TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_ar_invoices_no UNIQUE (company_id, invoice_no),
    CONSTRAINT ux_ar_invoices_idem UNIQUE (company_id, idempotency_key)
);

CREATE INDEX ix_ar_invoices_contact ON ar.invoices (company_id, contact_id);

CREATE TABLE ar.invoice_lines (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    invoice_id  UUID NOT NULL REFERENCES ar.invoices (id),
    company_id  UUID NOT NULL,
    account_code TEXT NOT NULL,          -- income/expense account
    description TEXT NOT NULL DEFAULT '',
    qty         NUMERIC(19,4) NOT NULL DEFAULT 1,
    unit_price  NUMERIC(19,4) NOT NULL DEFAULT 0,
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_code_id TEXT
);

CREATE TABLE ar.payments (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    payment_no     TEXT NOT NULL,
    contact_id     UUID,
    currency       TEXT NOT NULL,
    payment_date   DATE NOT NULL,
    amount         NUMERIC(19,4) NOT NULL DEFAULT 0,
    status         TEXT NOT NULL DEFAULT 'posted',   -- posted|void
    gl_entry_id    UUID,
    idempotency_key TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_ar_payments_no UNIQUE (company_id, payment_no),
    CONSTRAINT ux_ar_payments_idem UNIQUE (company_id, idempotency_key)
);

-- Allocations link a payment to an invoice, reducing the invoice's amount_paid.
CREATE TABLE ar.payment_allocations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    payment_id  UUID NOT NULL REFERENCES ar.payments (id),
    invoice_id  UUID NOT NULL REFERENCES ar.invoices (id),
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_ar_alloc UNIQUE (payment_id, invoice_id)
);

-- RLS: all ar rows are company-scoped.
ALTER TABLE ar.invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.invoices FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.invoice_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.payments FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.payment_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.payment_allocations FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ar_invoices" ON ar.invoices
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_invoice_lines" ON ar.invoice_lines
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_payments" ON ar.payments
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_allocations" ON ar.payment_allocations
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);