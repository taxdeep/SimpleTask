-- +goose Up
-- payroll schema: employees, pay runs and their per-employee lines. A
-- finalized pay run is posted to the GL through gl.Poster (ADR D10); the
-- module never writes gl rows itself. Payroll is Canada-only (CRA T4127,
-- Quebec excluded) and paid in CAD.

CREATE SCHEMA IF NOT EXISTS payroll;

-- GL account mapping, one row per company. The payable accounts must NOT be
-- control accounts: the bank module pays them out.
CREATE TABLE payroll.settings (
    company_id                 UUID PRIMARY KEY,
    wages_expense_account      TEXT NOT NULL DEFAULT '6100',
    employer_expense_account   TEXT NOT NULL DEFAULT '6110',
    remittance_payable_account TEXT NOT NULL DEFAULT '2300',
    net_pay_payable_account    TEXT NOT NULL DEFAULT '2310',
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT now(),
    version                    BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE payroll.employees (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id         UUID NOT NULL,
    employee_no        TEXT NOT NULL,
    first_name         TEXT NOT NULL,
    last_name          TEXT NOT NULL,
    email              TEXT NOT NULL DEFAULT '',
    province           TEXT NOT NULL CHECK (province IN
                         ('AB','BC','MB','NB','NL','NS','NT','NU','ON','PE','SK','YT')),
    pay_frequency      INT  NOT NULL CHECK (pay_frequency IN (52, 26, 24, 12)),
    pay_type           TEXT NOT NULL CHECK (pay_type IN ('salary', 'hourly')),
    annual_salary      NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (annual_salary >= 0),
    hourly_rate        NUMERIC(19,4) NOT NULL DEFAULT 0 CHECK (hourly_rate >= 0),
    default_hours      NUMERIC(9,2)  NOT NULL DEFAULT 0 CHECK (default_hours >= 0),
    -- TD1 claim amounts; NULL = not filed (the CRA default basic amount).
    federal_claim      NUMERIC(19,2) CHECK (federal_claim >= 0),
    provincial_claim   NUMERIC(19,2) CHECK (provincial_claim >= 0),
    ontario_dependants INT NOT NULL DEFAULT 0 CHECK (ontario_dependants >= 0),
    cpp_exempt         BOOLEAN NOT NULL DEFAULT FALSE,
    ei_exempt          BOOLEAN NOT NULL DEFAULT FALSE,
    hire_date          DATE NOT NULL,
    termination_date   DATE,
    status             TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'terminated')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by         UUID,
    version            BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_payroll_employee_no UNIQUE (company_id, employee_no)
);

-- Year-to-date amounts paid before the company started running payroll here
-- (a mid-year switch), so CPP/EI maximums stay right.
CREATE TABLE payroll.ytd_openings (
    company_id     UUID NOT NULL,
    employee_id    UUID NOT NULL REFERENCES payroll.employees (id),
    tax_year       INT  NOT NULL,
    gross          NUMERIC(19,2) NOT NULL DEFAULT 0,
    pensionable    NUMERIC(19,2) NOT NULL DEFAULT 0,
    insurable      NUMERIC(19,2) NOT NULL DEFAULT 0,
    cpp            NUMERIC(19,2) NOT NULL DEFAULT 0,
    cpp2           NUMERIC(19,2) NOT NULL DEFAULT 0,
    ei             NUMERIC(19,2) NOT NULL DEFAULT 0,
    federal_tax    NUMERIC(19,2) NOT NULL DEFAULT 0,
    provincial_tax NUMERIC(19,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (employee_id, tax_year)
);

CREATE TABLE payroll.runs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id    UUID NOT NULL,
    pay_frequency INT  NOT NULL CHECK (pay_frequency IN (52, 26, 24, 12)),
    period_start  DATE NOT NULL,
    period_end    DATE NOT NULL,
    pay_date      DATE NOT NULL,
    memo          TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'finalized')),
    gl_entry_id   UUID,
    -- post_seq counts finalizations, so a run reopened and finalized again
    -- posts under a fresh idempotency key.
    post_seq      INT NOT NULL DEFAULT 0,
    finalized_at  TIMESTAMPTZ,
    finalized_by  UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    UUID,
    version       BIGINT NOT NULL DEFAULT 1,
    CHECK (period_end >= period_start)
);

CREATE INDEX ix_payroll_runs_date ON payroll.runs (company_id, pay_date);

CREATE TABLE payroll.run_lines (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    run_id         UUID NOT NULL REFERENCES payroll.runs (id) ON DELETE CASCADE,
    employee_id    UUID NOT NULL REFERENCES payroll.employees (id),
    hours          NUMERIC(9,2)  NOT NULL DEFAULT 0,
    gross          NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (gross >= 0),
    cpp            NUMERIC(19,2) NOT NULL DEFAULT 0,
    cpp2           NUMERIC(19,2) NOT NULL DEFAULT 0,
    ei             NUMERIC(19,2) NOT NULL DEFAULT 0,
    federal_tax    NUMERIC(19,2) NOT NULL DEFAULT 0,
    provincial_tax NUMERIC(19,2) NOT NULL DEFAULT 0,
    net            NUMERIC(19,2) NOT NULL DEFAULT 0,
    employer_cpp   NUMERIC(19,2) NOT NULL DEFAULT 0,
    employer_cpp2  NUMERIC(19,2) NOT NULL DEFAULT 0,
    employer_ei    NUMERIC(19,2) NOT NULL DEFAULT 0,
    edition        TEXT NOT NULL DEFAULT '',
    CONSTRAINT ux_payroll_run_employee UNIQUE (run_id, employee_id)
);

CREATE INDEX ix_payroll_lines_employee ON payroll.run_lines (company_id, employee_id);

-- RLS: every payroll row is company-scoped.
ALTER TABLE payroll.settings     ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.settings     FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.employees    ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.employees    FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.ytd_openings ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.ytd_openings FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.runs         ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.runs         FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_lines    ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_lines    FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_payroll_settings" ON payroll.settings
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_employees" ON payroll.employees
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_ytd_openings" ON payroll.ytd_openings
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_runs" ON payroll.runs
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_run_lines" ON payroll.run_lines
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP SCHEMA IF EXISTS payroll CASCADE;
