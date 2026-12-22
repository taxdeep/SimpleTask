-- +goose Up
-- AR receipts go to Undeposited Funds by default (bank plan v0.15, decision
-- 2): an empty default_bank_account now means "the undeposited_funds role
-- account" instead of the fixed code 1000. Rows still holding the old
-- column default '1000' never chose it (there was no setting in the UI), so
-- they take the new default. ar.settings is under forced row-level
-- security: each company is updated with its own app.company_id.
ALTER TABLE ar.settings ALTER COLUMN default_bank_account SET DEFAULT '';

-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE ar.settings SET default_bank_account = ''
        WHERE company_id = c.id AND default_bank_account = '1000';
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE ar.settings ALTER COLUMN default_bank_account SET DEFAULT '1000';
