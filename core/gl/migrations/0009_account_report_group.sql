-- +goose Up
-- Report groups and sub-accounts (v0.17).
--
-- report_group places an account in the financial statements: the balance
-- sheet's current / non-current split and the income statement's gross
-- profit and "other" income and expenses. The groups of each account type
-- are fixed (glapi.ReportGroups); the check below keeps the two in step.
--
-- parent_id (in the table since 0001, unused until now) makes an account a
-- sub-account of another one: the reports show the parent with its
-- sub-accounts under it and a "Total for" line. One level only, same type
-- and group as the parent; the chart store enforces that.
ALTER TABLE gl.accounts ADD COLUMN report_group TEXT NOT NULL DEFAULT '';

-- The group an account gets when none is chosen: from its type, the module
-- that owns it and its code (the Citus default chart's numbering, which is
-- also the usual Canadian one).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.infer_report_group(t gl_account_type, code TEXT, control TEXT)
RETURNS TEXT LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE t
        WHEN 'asset' THEN CASE
            WHEN control = 'bank' OR left(code, 2) = '10' THEN 'cash'
            WHEN control = 'ar' THEN 'receivable'
            WHEN left(code, 2) BETWEEN '15' AND '18' THEN 'fixed_asset'
            WHEN left(code, 2) = '19' THEN 'other_asset'
            ELSE 'current_asset' END
        WHEN 'liability' THEN CASE
            WHEN control = 'ap' THEN 'payable'
            WHEN control = 'bank' THEN 'credit_card'
            WHEN left(code, 2) BETWEEN '25' AND '29' THEN 'long_term_liability'
            ELSE 'current_liability' END
        WHEN 'equity' THEN 'equity'
        WHEN 'income' THEN CASE
            WHEN left(code, 1) IN ('8', '9') THEN 'other_income'
            ELSE 'income' END
        ELSE CASE
            WHEN left(code, 1) = '5' THEN 'cogs'
            WHEN left(code, 2) = '79' OR left(code, 1) IN ('8', '9') THEN 'other_expense'
            ELSE 'expense' END
    END
$$;
-- +goose StatementEnd

-- Every insert path (chart, bank, payroll, tax, provisioning) gets a group
-- without knowing about it; a type change without a new group re-infers it.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_account_report_group()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.report_group = ''
       OR (TG_OP = 'UPDATE' AND NEW.type <> OLD.type AND NEW.report_group = OLD.report_group) THEN
        NEW.report_group := gl.infer_report_group(NEW.type, NEW.code, NEW.control_module);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_gl_accounts_report_group
    BEFORE INSERT OR UPDATE ON gl.accounts
    FOR EACH ROW
    EXECUTE FUNCTION gl.fn_account_report_group();

-- Existing accounts. gl.accounts is under forced row-level security, so each
-- company is updated with its own app.company_id (transaction-local).
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE gl.accounts
        SET report_group = gl.infer_report_group(type, code, control_module)
        WHERE company_id = c.id AND report_group = '';
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE gl.accounts ADD CONSTRAINT ck_gl_accounts_report_group CHECK (
       (type = 'asset'     AND report_group IN ('cash', 'receivable', 'current_asset', 'fixed_asset', 'other_asset'))
    OR (type = 'liability' AND report_group IN ('payable', 'credit_card', 'current_liability', 'long_term_liability'))
    OR (type = 'equity'    AND report_group = 'equity')
    OR (type = 'income'    AND report_group IN ('income', 'other_income'))
    OR (type = 'expense'   AND report_group IN ('cogs', 'expense', 'other_expense')));

ALTER TABLE gl.accounts ADD CONSTRAINT ck_gl_accounts_not_own_parent CHECK (parent_id IS NULL OR parent_id <> id);

-- Reports read lines by account and date.
CREATE INDEX IF NOT EXISTS ix_gl_entries_date ON gl.journal_entries (company_id, entry_date);

-- +goose Down
DROP INDEX IF EXISTS gl.ix_gl_entries_date;
ALTER TABLE gl.accounts DROP CONSTRAINT IF EXISTS ck_gl_accounts_not_own_parent;
ALTER TABLE gl.accounts DROP CONSTRAINT IF EXISTS ck_gl_accounts_report_group;
DROP TRIGGER IF EXISTS trg_gl_accounts_report_group ON gl.accounts;
DROP FUNCTION IF EXISTS gl.fn_account_report_group();
DROP FUNCTION IF EXISTS gl.infer_report_group(gl_account_type, TEXT, TEXT);
ALTER TABLE gl.accounts DROP COLUMN IF EXISTS report_group;
