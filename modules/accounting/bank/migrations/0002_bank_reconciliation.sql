-- +goose Up
-- Bank reconciliation (银行对账): match a bank statement against the ledger.
-- What is reconciled are the posted gl.journal_lines on the bank account's GL
-- account, so bank transactions, the opening balance, AR receipts / AP
-- payments made to that account and manual journals all take part.

CREATE TABLE bank.reconciliations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id        UUID NOT NULL,
    account_id        UUID NOT NULL REFERENCES bank.accounts (id),
    statement_date    DATE NOT NULL,
    -- Ending balance printed on the statement.
    statement_balance NUMERIC(19,4) NOT NULL,
    -- Cleared balance carried in: the previous completed statement's balance.
    opening_balance   NUMERIC(19,4) NOT NULL DEFAULT 0,
    status            TEXT NOT NULL DEFAULT 'draft',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by        UUID,
    completed_at      TIMESTAMPTZ,
    completed_by      UUID,
    version           BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_bank_recon_status CHECK (status IN ('draft', 'completed'))
);

-- At most one reconciliation in progress per bank account.
CREATE UNIQUE INDEX ux_bank_recon_one_draft ON bank.reconciliations (account_id)
    WHERE status = 'draft';
CREATE INDEX ix_bank_recon_account ON bank.reconciliations (company_id, account_id, statement_date);

-- A ledger line is cleared at most once, ever (the primary key).
-- No FK to gl.journal_lines: modules do not hold constraints into the engine's
-- schema; the service only clears posted lines of the account's GL account,
-- and posted lines are immutable.
CREATE TABLE bank.cleared_lines (
    journal_line_id   UUID PRIMARY KEY,
    company_id        UUID NOT NULL,
    reconciliation_id UUID NOT NULL REFERENCES bank.reconciliations (id) ON DELETE CASCADE,
    -- debit - credit of the line (account currency) when it was cleared.
    amount            NUMERIC(20,4) NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by        UUID
);
CREATE INDEX ix_bank_cleared_recon ON bank.cleared_lines (reconciliation_id);

ALTER TABLE bank.reconciliations ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.reconciliations FORCE ROW LEVEL SECURITY;
ALTER TABLE bank.cleared_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.cleared_lines FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_bank_reconciliations" ON bank.reconciliations
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_bank_cleared_lines" ON bank.cleared_lines
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE bank.cleared_lines;
DROP TABLE bank.reconciliations;
