-- +goose Up
-- ap schema: vendor bills, bill lines, payments (cheques) and allocations.
-- The AP control account lives in gl.accounts with control_module='ap'.
-- A module posts to GL through gl.Poster (ADR D10).

CREATE SCHEMA IF NOT EXISTS ap;

CREATE TABLE ap.bills (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    bill_no        TEXT NOT NULL,
    vendor_id      UUID,
    currency       TEXT NOT NULL,
    bill_date      DATE NOT NULL,
    due_date       DATE,
    status         TEXT NOT NULL DEFAULT 'posted',   -- draft|posted|void|paid
    subtotal       NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_total      NUMERIC(19,4) NOT NULL DEFAULT 0,
    total          NUMERIC(19,4) NOT NULL DEFAULT 0,
    amount_paid    NUMERIC(19,4) NOT NULL DEFAULT 0,
    gl_entry_id    UUID,
    idempotency_key TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_ap_bills_no UNIQUE (company_id, bill_no),
    CONSTRAINT ux_ap_bills_idem UNIQUE (company_id, idempotency_key)
);

CREATE INDEX ix_ap_bills_vendor ON ap.bills (company_id, vendor_id);

CREATE TABLE ap.bill_lines (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bill_id     UUID NOT NULL REFERENCES ap.bills (id),
    company_id  UUID NOT NULL,
    account_code TEXT NOT NULL,          -- expense/asset account
    description TEXT NOT NULL DEFAULT '',
    qty         NUMERIC(19,4) NOT NULL DEFAULT 1,
    unit_price  NUMERIC(19,4) NOT NULL DEFAULT 0,
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_code_id TEXT
);

CREATE TABLE ap.payments (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    payment_no     TEXT NOT NULL,
    vendor_id      UUID,
    currency       TEXT NOT NULL,
    payment_date   DATE NOT NULL,
    amount         NUMERIC(19,4) NOT NULL DEFAULT 0,
    status         TEXT NOT NULL DEFAULT 'posted',
    gl_entry_id    UUID,
    idempotency_key TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_ap_payments_no UNIQUE (company_id, payment_no),
    CONSTRAINT ux_ap_payments_idem UNIQUE (company_id, idempotency_key)
);

CREATE TABLE ap.payment_allocations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    payment_id  UUID NOT NULL REFERENCES ap.payments (id),
    bill_id     UUID NOT NULL REFERENCES ap.bills (id),
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_ap_alloc UNIQUE (payment_id, bill_id)
);

ALTER TABLE ap.bills ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.bills FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.bill_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.bill_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.payments FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.payment_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.payment_allocations FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ap_bills" ON ap.bills
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_bill_lines" ON ap.bill_lines
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_payments" ON ap.payments
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_allocations" ON ap.payment_allocations
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);