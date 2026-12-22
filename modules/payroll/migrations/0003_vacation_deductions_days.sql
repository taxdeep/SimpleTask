-- +goose Up
-- Vacation pay (paid each pay or accrued), deductions other than CPP, EI and
-- income tax, and hours entered by day.

ALTER TABLE payroll.employees
    ADD COLUMN vacation_method  TEXT NOT NULL DEFAULT 'none'
        CHECK (vacation_method IN ('none', 'each_pay', 'accrue')),
    ADD COLUMN vacation_rate    NUMERIC(5,2)  NOT NULL DEFAULT 4 CHECK (vacation_rate BETWEEN 0 AND 100),
    -- Vacation pay already owed when payroll started here.
    ADD COLUMN vacation_opening NUMERIC(19,2) NOT NULL DEFAULT 0,
    -- Split hours entered by day into regular and overtime (BC rules only).
    ADD COLUMN auto_overtime    BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE payroll.settings
    ADD COLUMN vacation_payable_account   TEXT NOT NULL DEFAULT '2330',
    ADD COLUMN vacation_expense_account   TEXT NOT NULL DEFAULT '6130',
    ADD COLUMN deductions_payable_account TEXT NOT NULL DEFAULT '2340',
    ADD COLUMN advances_account           TEXT NOT NULL DEFAULT '1250';

ALTER TABLE payroll.run_lines
    ADD COLUMN vacation_accrued NUMERIC(19,2) NOT NULL DEFAULT 0,
    ADD COLUMN vacation_used    NUMERIC(19,2) NOT NULL DEFAULT 0, -- paid out of the balance
    ADD COLUMN vacation_balance NUMERIC(19,2) NOT NULL DEFAULT 0, -- owed after this pay
    ADD COLUMN other_deductions NUMERIC(19,2) NOT NULL DEFAULT 0, -- sum of run_deductions
    ADD COLUMN pretax           NUMERIC(19,2) NOT NULL DEFAULT 0, -- T4127 F + U1, from periodic pay
    ADD COLUMN bonus_pretax     NUMERIC(19,2) NOT NULL DEFAULT 0; -- T4127 F3, from the bonus

ALTER TABLE payroll.run_earnings
    -- '' entered by hand; the others are recomputed with the run.
    ADD COLUMN source TEXT NOT NULL DEFAULT '' CHECK (source IN ('', 'days', 'vacation'));

-- What is deducted from an employee every pay.
CREATE TABLE payroll.employee_deductions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    employee_id UUID NOT NULL REFERENCES payroll.employees (id) ON DELETE CASCADE,
    seq         INT  NOT NULL,
    type        TEXT NOT NULL, -- modules/payroll/deductions.go
    amount      NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    percent     NUMERIC(6,3)  NOT NULL DEFAULT 0 CHECK (percent BETWEEN 0 AND 100), -- of pay without tips
    limit_total NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (limit_total >= 0), -- 0 = no end
    memo        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX ix_payroll_employee_deductions ON payroll.employee_deductions (company_id, employee_id);

CREATE TABLE payroll.run_deductions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id   UUID NOT NULL,
    line_id      UUID NOT NULL REFERENCES payroll.run_lines (id) ON DELETE CASCADE,
    seq          INT  NOT NULL,
    type         TEXT NOT NULL,
    amount       NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    -- What should have been taken; more than amount when the pay was too small.
    wanted       NUMERIC(19,2) NOT NULL DEFAULT 0,
    memo         TEXT NOT NULL DEFAULT '',
    recurring_id UUID REFERENCES payroll.employee_deductions (id) ON DELETE SET NULL,
    -- auto rows follow the employee's recurring deduction until finalized.
    auto         BOOLEAN NOT NULL DEFAULT FALSE,
    CONSTRAINT ux_payroll_deduction_seq UNIQUE (line_id, seq)
);
CREATE INDEX ix_payroll_run_deductions_recurring ON payroll.run_deductions (recurring_id);

CREATE TABLE payroll.run_day_hours (
    company_id UUID NOT NULL,
    line_id    UUID NOT NULL REFERENCES payroll.run_lines (id) ON DELETE CASCADE,
    work_date  DATE NOT NULL,
    hours      NUMERIC(4,2) NOT NULL CHECK (hours > 0 AND hours <= 24),
    PRIMARY KEY (line_id, work_date)
);

ALTER TABLE payroll.employee_deductions ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.employee_deductions FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_deductions      ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_deductions      FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_day_hours       ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_day_hours       FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_payroll_employee_deductions" ON payroll.employee_deductions
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_run_deductions" ON payroll.run_deductions
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_run_day_hours" ON payroll.run_day_hours
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE IF EXISTS payroll.run_day_hours;
DROP TABLE IF EXISTS payroll.run_deductions;
DROP TABLE IF EXISTS payroll.employee_deductions;
ALTER TABLE payroll.run_earnings DROP COLUMN IF EXISTS source;
ALTER TABLE payroll.run_lines
    DROP COLUMN IF EXISTS vacation_accrued, DROP COLUMN IF EXISTS vacation_used,
    DROP COLUMN IF EXISTS vacation_balance, DROP COLUMN IF EXISTS other_deductions,
    DROP COLUMN IF EXISTS pretax, DROP COLUMN IF EXISTS bonus_pretax;
ALTER TABLE payroll.settings
    DROP COLUMN IF EXISTS vacation_payable_account, DROP COLUMN IF EXISTS vacation_expense_account,
    DROP COLUMN IF EXISTS deductions_payable_account, DROP COLUMN IF EXISTS advances_account;
ALTER TABLE payroll.employees
    DROP COLUMN IF EXISTS vacation_method, DROP COLUMN IF EXISTS vacation_rate,
    DROP COLUMN IF EXISTS vacation_opening, DROP COLUMN IF EXISTS auto_overtime;
