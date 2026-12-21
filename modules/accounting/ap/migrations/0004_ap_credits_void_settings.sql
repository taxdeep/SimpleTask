-- +goose Up
-- Business line phase BL-2 (docs/ui-design/business-lines/BL-01 §2.5, §2.6,
-- §2.11): void fields, vendor credits with their own allocations to bills,
-- and the per-company AP settings.

ALTER TABLE ap.bills
    ADD COLUMN void_reason   TEXT NOT NULL DEFAULT '',
    ADD COLUMN voided_at     TIMESTAMPTZ,
    ADD COLUMN voided_by     UUID,
    ADD COLUMN void_entry_id UUID;
ALTER TABLE ap.payments
    ADD COLUMN void_reason   TEXT NOT NULL DEFAULT '',
    ADD COLUMN voided_at     TIMESTAMPTZ,
    ADD COLUMN voided_by     UUID,
    ADD COLUMN void_entry_id UUID;

-- Vendor credits: debit AP control, credit expense (+ input tax). A credit is
-- allocated to bills like a payment (ap.credit_allocations).
CREATE TABLE ap.credits (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID NOT NULL,
    credit_no       TEXT NOT NULL,
    vendor_id       UUID,
    currency        TEXT NOT NULL,
    issue_date      DATE NOT NULL,
    status          TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'void')),
    vendor_ref      TEXT NOT NULL DEFAULT '',
    memo            TEXT NOT NULL DEFAULT '',
    source_type     TEXT,                    -- 'bill' when issued against one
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
    CONSTRAINT ux_ap_credits_no UNIQUE (company_id, credit_no),
    CONSTRAINT ux_ap_credits_idem UNIQUE (company_id, idempotency_key)
);
CREATE INDEX ix_ap_credits_date    ON ap.credits (company_id, issue_date);
CREATE INDEX ix_ap_credits_vendor ON ap.credits (company_id, vendor_id);
CREATE INDEX ix_ap_credits_source  ON ap.credits (company_id, source_id);

CREATE TABLE ap.credit_lines (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    credit_id      UUID NOT NULL REFERENCES ap.credits (id),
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
CREATE INDEX ix_ap_credit_lines_credit ON ap.credit_lines (credit_id);

CREATE TABLE ap.credit_taxes (
    credit_id  UUID NOT NULL REFERENCES ap.credits (id),
    company_id UUID NOT NULL,
    tax_code   TEXT NOT NULL,
    tax_type   TEXT NOT NULL DEFAULT '',
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    recoverable NUMERIC(19,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (credit_id, tax_code)
);

CREATE TABLE ap.credit_allocations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL,
    credit_id  UUID NOT NULL REFERENCES ap.credits (id),
    bill_id    UUID NOT NULL REFERENCES ap.bills (id),
    amount     NUMERIC(19,4) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    CONSTRAINT ux_ap_credit_alloc UNIQUE (credit_id, bill_id)
);
CREATE INDEX ix_ap_credit_alloc_bill ON ap.credit_allocations (company_id, bill_id);

-- One row per company; a missing row means every default below.
CREATE TABLE ap.settings (
    company_id           UUID PRIMARY KEY,
    default_terms_days   INT  NOT NULL DEFAULT 30 CHECK (default_terms_days BETWEEN 0 AND 365),
    default_account      TEXT NOT NULL DEFAULT '6000',
    default_tax_code     TEXT NOT NULL DEFAULT '',
    default_bank_account TEXT NOT NULL DEFAULT '1000',
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by           UUID,
    version              BIGINT NOT NULL DEFAULT 1
);

ALTER TABLE ap.credits ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.credits FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_taxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_taxes FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.credit_allocations FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.settings FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ap_credits" ON ap.credits
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_credit_lines" ON ap.credit_lines
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_credit_taxes" ON ap.credit_taxes
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_credit_allocations" ON ap.credit_allocations
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_settings" ON ap.settings
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE ap.settings;
DROP TABLE ap.credit_allocations;
DROP TABLE ap.credit_taxes;
DROP TABLE ap.credit_lines;
DROP TABLE ap.credits;
ALTER TABLE ap.payments
    DROP COLUMN void_entry_id, DROP COLUMN voided_by, DROP COLUMN voided_at, DROP COLUMN void_reason;
ALTER TABLE ap.bills
    DROP COLUMN void_entry_id, DROP COLUMN voided_by, DROP COLUMN voided_at, DROP COLUMN void_reason;
