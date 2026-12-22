-- +goose Up
-- Bank plan v0.15: split transactions (B10), transfers between bank
-- accounts (B6) and bank deposits from undeposited funds (B7). All three
-- are rows of bank.transactions, told apart by kind, so voiding, the
-- register and reconciliation treat them alike.
--   entry:    a deposit or withdrawal against one or more counter accounts
--             (bank.transaction_lines); account_id is the bank account.
--   transfer: account_id pays amount (as a negative), to_account_id receives
--             to_amount; fx_amount is the base-currency exchange difference
--             posted to the exchange gain / loss account (+ gain, - loss).
--   deposit:  receipts held in undeposited funds (bank.deposit_items) moved
--             to account_id in one amount.
ALTER TABLE bank.transactions
    ADD COLUMN kind          TEXT NOT NULL DEFAULT 'entry',
    ADD COLUMN to_account_id UUID REFERENCES bank.accounts (id),
    ADD COLUMN to_amount     NUMERIC(19,4),
    ADD COLUMN fx_amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    ADD COLUMN reference     TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT ck_bank_tx_kind CHECK (kind IN ('entry', 'transfer', 'deposit')),
    ADD CONSTRAINT ck_bank_tx_transfer CHECK (
        (kind = 'transfer') = (to_account_id IS NOT NULL AND to_amount IS NOT NULL));

CREATE INDEX ix_bank_tx_to_account ON bank.transactions (company_id, to_account_id)
    WHERE to_account_id IS NOT NULL;

-- The counter lines of an entry: amount is signed like the transaction
-- (+ money in, - money out) and includes the tax of tax_code.
CREATE TABLE bank.transaction_lines (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    transaction_id UUID NOT NULL REFERENCES bank.transactions (id) ON DELETE CASCADE,
    line_no        INT  NOT NULL,
    account_code   TEXT NOT NULL,
    amount         NUMERIC(19,4) NOT NULL,
    tax_code       TEXT NOT NULL DEFAULT '',
    memo           TEXT NOT NULL DEFAULT '',
    CONSTRAINT ux_bank_tx_lines UNIQUE (transaction_id, line_no),
    CONSTRAINT ck_bank_tx_lines_amount CHECK (amount <> 0)
);

-- The undeposited-funds ledger lines a deposit moved to the bank. released
-- is set when the deposit is voided, so the receipts can be deposited again;
-- a line is in at most one live deposit.
CREATE TABLE bank.deposit_items (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID NOT NULL,
    transaction_id  UUID NOT NULL REFERENCES bank.transactions (id) ON DELETE CASCADE,
    journal_line_id UUID NOT NULL,
    amount          NUMERIC(19,4) NOT NULL,
    released        BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX ux_bank_deposit_items_line ON bank.deposit_items (journal_line_id)
    WHERE NOT released;
CREATE INDEX ix_bank_deposit_items_tx ON bank.deposit_items (transaction_id);

ALTER TABLE bank.transaction_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.transaction_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE bank.deposit_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.deposit_items FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_bank_transaction_lines" ON bank.transaction_lines
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_bank_deposit_items" ON bank.deposit_items
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- A bank account renamed in the chart of accounts kept its old name here
-- (the bank page now shows the GL name; this brings the stored copy in
-- step). bank.accounts is under forced row-level security: each company is
-- updated with its own app.company_id; a name another account already uses
-- is left alone.
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE bank.accounts a SET name = g.name
        FROM gl.accounts g
        WHERE a.company_id = c.id AND g.id = a.gl_account_id AND a.name <> g.name
          AND NOT EXISTS (SELECT 1 FROM bank.accounts o
                          WHERE o.company_id = a.company_id AND o.id <> a.id AND o.name = g.name);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS bank.deposit_items;
DROP TABLE IF EXISTS bank.transaction_lines;
DROP INDEX IF EXISTS bank.ix_bank_tx_to_account;
ALTER TABLE bank.transactions
    DROP CONSTRAINT IF EXISTS ck_bank_tx_transfer,
    DROP CONSTRAINT IF EXISTS ck_bank_tx_kind,
    DROP COLUMN reference,
    DROP COLUMN fx_amount,
    DROP COLUMN to_amount,
    DROP COLUMN to_account_id,
    DROP COLUMN kind;
