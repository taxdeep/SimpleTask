-- +goose Up
-- A pay line becomes a list of earnings (hours, tips, bonus, commission…),
-- taxed and posted by type; employees get the details a T4 needs; pay lines
-- record how each person was paid.

ALTER TABLE payroll.employees
    -- AES-GCM ciphertext (core/fieldcrypt); the key is not in the database.
    ADD COLUMN sin_enc        BYTEA,
    ADD COLUMN sin_last3      TEXT NOT NULL DEFAULT '',
    ADD COLUMN sin_expiry     DATE,          -- SINs starting with 9 expire
    ADD COLUMN birth_date     DATE,
    ADD COLUMN job_title      TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_line   TEXT NOT NULL DEFAULT '',
    ADD COLUMN city           TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_region TEXT NOT NULL DEFAULT '',
    ADD COLUMN postal_code    TEXT NOT NULL DEFAULT '',
    ADD COLUMN dental_code    INT CHECK (dental_code BETWEEN 1 AND 5), -- T4 box 45
    ADD COLUMN payment_method TEXT NOT NULL DEFAULT 'cheque'
        CHECK (payment_method IN ('cheque', 'transfer', 'cash'));

ALTER TABLE payroll.settings
    ADD COLUMN tips_payable_account  TEXT NOT NULL DEFAULT '2320',
    ADD COLUMN reimbursement_account TEXT NOT NULL DEFAULT '6120';

ALTER TABLE payroll.runs
    -- off_cycle: a separate payment (bonus…), every taxable amount in it is
    -- taxed with the bonus method.
    ADD COLUMN run_type TEXT NOT NULL DEFAULT 'regular' CHECK (run_type IN ('regular', 'off_cycle'));

ALTER TABLE payroll.run_lines
    ALTER COLUMN hours TYPE NUMERIC(12,5),
    -- Frozen at finalization, so a later move does not rewrite history.
    ADD COLUMN province       TEXT NOT NULL DEFAULT '',
    ADD COLUMN bonus          NUMERIC(19,2) NOT NULL DEFAULT 0, -- part of gross taxed as a bonus
    ADD COLUMN bonus_f5       NUMERIC(19,2) NOT NULL DEFAULT 0, -- T4127 factor F5B
    ADD COLUMN pensionable    NUMERIC(19,2) NOT NULL DEFAULT 0,
    ADD COLUMN insurable      NUMERIC(19,2) NOT NULL DEFAULT 0,
    ADD COLUMN tips           NUMERIC(19,2) NOT NULL DEFAULT 0, -- part of gross, paid out here
    ADD COLUMN tips_paid      NUMERIC(19,2) NOT NULL DEFAULT 0, -- part of gross, already paid in cash
    ADD COLUMN non_taxable    NUMERIC(19,2) NOT NULL DEFAULT 0, -- on top of gross
    ADD COLUMN payment_method TEXT NOT NULL DEFAULT 'cheque'
        CHECK (payment_method IN ('cheque', 'transfer', 'cash')),
    ADD COLUMN payment_ref    TEXT NOT NULL DEFAULT '';

CREATE TABLE payroll.run_earnings (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL,
    line_id    UUID NOT NULL REFERENCES payroll.run_lines (id) ON DELETE CASCADE,
    seq        INT  NOT NULL,
    type       TEXT NOT NULL, -- modules/payroll/earnings.go
    hours      NUMERIC(12,5) NOT NULL DEFAULT 0 CHECK (hours >= 0),
    rate       NUMERIC(19,4) NOT NULL DEFAULT 0 CHECK (rate >= 0),
    amount     NUMERIC(19,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    memo       TEXT NOT NULL DEFAULT '',
    CONSTRAINT ux_payroll_earning_seq UNIQUE (line_id, seq)
);

ALTER TABLE payroll.run_earnings ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.run_earnings FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_payroll_run_earnings" ON payroll.run_earnings
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- Existing lines: one "regular" earning each. Row security applies to the
-- migrating role too, so go company by company.
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE payroll.run_lines l
           SET province    = e.province,
               pensionable = CASE WHEN e.cpp_exempt THEN 0 ELSE l.gross END,
               insurable   = CASE WHEN e.ei_exempt THEN 0 ELSE l.gross END
          FROM payroll.employees e
         WHERE e.id = l.employee_id AND l.company_id = c.id;
        INSERT INTO payroll.run_earnings (company_id, line_id, seq, type, hours, rate, amount)
        SELECT l.company_id, l.id, 1, 'regular', l.hours,
               CASE WHEN e.pay_type <> 'hourly' THEN 0
                    WHEN l.hours > 0 THEN ROUND(l.gross / l.hours, 4)
                    ELSE e.hourly_rate END,
               l.gross
          FROM payroll.run_lines l JOIN payroll.employees e ON e.id = l.employee_id
         WHERE l.company_id = c.id;
    END LOOP;
    PERFORM set_config('app.company_id', '', true);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS payroll.run_earnings;
ALTER TABLE payroll.run_lines
    DROP COLUMN IF EXISTS province, DROP COLUMN IF EXISTS bonus, DROP COLUMN IF EXISTS bonus_f5,
    DROP COLUMN IF EXISTS pensionable, DROP COLUMN IF EXISTS insurable, DROP COLUMN IF EXISTS tips,
    DROP COLUMN IF EXISTS tips_paid, DROP COLUMN IF EXISTS non_taxable,
    DROP COLUMN IF EXISTS payment_method, DROP COLUMN IF EXISTS payment_ref;
ALTER TABLE payroll.runs DROP COLUMN IF EXISTS run_type;
ALTER TABLE payroll.settings
    DROP COLUMN IF EXISTS tips_payable_account, DROP COLUMN IF EXISTS reimbursement_account;
ALTER TABLE payroll.employees
    DROP COLUMN IF EXISTS sin_enc, DROP COLUMN IF EXISTS sin_last3, DROP COLUMN IF EXISTS sin_expiry,
    DROP COLUMN IF EXISTS birth_date, DROP COLUMN IF EXISTS job_title, DROP COLUMN IF EXISTS address_line,
    DROP COLUMN IF EXISTS city, DROP COLUMN IF EXISTS address_region, DROP COLUMN IF EXISTS postal_code,
    DROP COLUMN IF EXISTS dental_code, DROP COLUMN IF EXISTS payment_method;
