-- +goose Up
-- Filing with the government: who the employer is to the CRA, what was sent
-- to it (remittances, T4 returns) and records of employment.

CREATE TABLE payroll.filing_details (
    company_id      UUID PRIMARY KEY,
    legal_name      TEXT NOT NULL DEFAULT '',
    payroll_account TEXT NOT NULL DEFAULT '', -- 123456789RP0001
    remitter_type   TEXT NOT NULL DEFAULT 'regular'
        CHECK (remitter_type IN ('quarterly', 'regular', 'threshold1', 'threshold2')),
    address_line    TEXT NOT NULL DEFAULT '',
    city            TEXT NOT NULL DEFAULT '',
    region          TEXT NOT NULL DEFAULT '',
    postal_code     TEXT NOT NULL DEFAULT '',
    contact_first   TEXT NOT NULL DEFAULT '',
    contact_last    TEXT NOT NULL DEFAULT '',
    contact_phone   TEXT NOT NULL DEFAULT '', -- ten digits
    contact_ext     TEXT NOT NULL DEFAULT '',
    contact_email   TEXT NOT NULL DEFAULT '',
    rpp_number      TEXT NOT NULL DEFAULT '', -- pension plan registration, T4 box 50
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         BIGINT NOT NULL DEFAULT 1
);

-- Payments made to the CRA. A record only: the bank module posts the money.
CREATE TABLE payroll.remittances (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL,
    period_end DATE NOT NULL, -- last day of the remitting period it is for
    paid_on    DATE NOT NULL,
    amount     NUMERIC(19,2) NOT NULL CHECK (amount > 0),
    reference  TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID
);
CREATE INDEX ix_payroll_remittances ON payroll.remittances (company_id, period_end);

-- T4 amounts payroll does not know: benefits, donations, pension adjustment…
CREATE TABLE payroll.t4_adjustments (
    company_id  UUID NOT NULL,
    employee_id UUID NOT NULL REFERENCES payroll.employees (id),
    tax_year    INT  NOT NULL,
    box         TEXT NOT NULL,
    amount      NUMERIC(19,2) NOT NULL, -- added to what payroll works out
    PRIMARY KEY (employee_id, tax_year, box)
);

-- A T4 file as it was produced. Only filed ones count when looking for slips
-- that are new or have changed since.
CREATE TABLE payroll.t4_filings (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id   UUID NOT NULL,
    tax_year     INT  NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('original', 'amended')),
    status       TEXT NOT NULL DEFAULT 'prepared' CHECK (status IN ('prepared', 'filed')),
    note         TEXT NOT NULL DEFAULT '',
    employer     JSONB NOT NULL,
    filed_on     DATE,
    confirmation TEXT NOT NULL DEFAULT '',
    seq          INT  NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   UUID,
    CONSTRAINT ux_payroll_t4_filing_seq UNIQUE (company_id, tax_year, seq)
);
CREATE UNIQUE INDEX ux_payroll_t4_filing_prepared ON payroll.t4_filings (company_id, tax_year)
    WHERE status = 'prepared';

CREATE TABLE payroll.t4_filed_slips (
    company_id  UUID NOT NULL,
    filing_id   UUID NOT NULL REFERENCES payroll.t4_filings (id) ON DELETE CASCADE,
    employee_id UUID NOT NULL REFERENCES payroll.employees (id),
    province    TEXT NOT NULL,
    action      TEXT NOT NULL CHECK (action IN ('O', 'A', 'C')),
    data        JSONB NOT NULL, -- no SIN in here
    sin_enc     BYTEA,          -- NULL = filed without one
    PRIMARY KEY (filing_id, employee_id, province)
);

CREATE TABLE payroll.roes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    employee_id UUID NOT NULL REFERENCES payroll.employees (id),
    status      TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'issued')),
    serial_no   TEXT NOT NULL DEFAULT '', -- given by ROE Web
    last_day    DATE NOT NULL,
    data        JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  UUID,
    version     BIGINT NOT NULL DEFAULT 1
);
CREATE INDEX ix_payroll_roes ON payroll.roes (company_id, employee_id);

ALTER TABLE payroll.filing_details ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.filing_details FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.remittances    ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.remittances    FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_adjustments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_adjustments FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_filings     ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_filings     FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_filed_slips ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_filed_slips FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.roes           ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.roes           FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_payroll_filing_details" ON payroll.filing_details
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_remittances" ON payroll.remittances
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_t4_adjustments" ON payroll.t4_adjustments
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_t4_filings" ON payroll.t4_filings
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_t4_filed_slips" ON payroll.t4_filed_slips
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_roes" ON payroll.roes
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE IF EXISTS payroll.roes;
DROP TABLE IF EXISTS payroll.t4_filed_slips;
DROP TABLE IF EXISTS payroll.t4_filings;
DROP TABLE IF EXISTS payroll.t4_adjustments;
DROP TABLE IF EXISTS payroll.remittances;
DROP TABLE IF EXISTS payroll.filing_details;
