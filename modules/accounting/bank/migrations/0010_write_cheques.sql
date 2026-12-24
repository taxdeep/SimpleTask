-- +goose Up
-- A cheque written on the cheque form is a bank entry (kind entry, with its
-- cheque in bank.cheques) that also keeps who it was made out to, whether
-- its lines were entered with tax, and its tax by component.
ALTER TABLE bank.transactions
    -- parties.parties row of the payee; NULL for a name typed in once.
    ADD COLUMN payee_id     UUID,
    ADD COLUMN payee        TEXT NOT NULL DEFAULT '',
    ADD COLUMN memo         TEXT NOT NULL DEFAULT '',
    -- Whether the line amounts were entered including tax, as every other
    -- bank entry's are.
    ADD COLUMN tax_included BOOLEAN NOT NULL DEFAULT TRUE;

-- The part of amount that is tax; NULL where it was not recorded.
ALTER TABLE bank.transaction_lines ADD COLUMN tax_amount NUMERIC(19,4);

CREATE TABLE bank.transaction_taxes (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    transaction_id UUID NOT NULL REFERENCES bank.transactions (id) ON DELETE CASCADE,
    position       INT  NOT NULL,
    tax_code       TEXT NOT NULL,
    tax_type       TEXT NOT NULL DEFAULT '',
    amount         NUMERIC(19,4) NOT NULL,
    recoverable    NUMERIC(19,4) NOT NULL DEFAULT 0,
    CONSTRAINT ux_bank_transaction_taxes UNIQUE (transaction_id, tax_code)
);
ALTER TABLE bank.transaction_taxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.transaction_taxes FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_bank_transaction_taxes" ON bank.transaction_taxes
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE bank.transaction_taxes;
ALTER TABLE bank.transaction_lines DROP COLUMN tax_amount;
ALTER TABLE bank.transactions
    DROP COLUMN tax_included,
    DROP COLUMN memo,
    DROP COLUMN payee,
    DROP COLUMN payee_id;
