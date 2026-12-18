-- +goose Up
-- bank schema: bank accounts and their transactions. Each bank account maps to
-- a gl.accounts row with control_module='bank' (asset type). A bank transaction
-- is recorded here AND posted to GL through gl.Poster (ADR D10), so the bank
-- balance always reconciles with the ledger.

CREATE SCHEMA IF NOT EXISTS bank;

CREATE TABLE bank.accounts (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    name           TEXT NOT NULL,
    account_number TEXT NOT NULL DEFAULT '',   -- last 4 / institution, for display
    currency       TEXT NOT NULL DEFAULT 'CAD',
    gl_account_id  UUID NOT NULL,              -- gl.accounts row (asset, control_module='bank')
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    opening_balance NUMERIC(19,4) NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_bank_accounts_name UNIQUE (company_id, name)
);

CREATE TABLE bank.transactions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     UUID NOT NULL,
    account_id     UUID NOT NULL REFERENCES bank.accounts (id),
    tx_date        DATE NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    amount         NUMERIC(19,4) NOT NULL DEFAULT 0,   -- signed: + deposit, - withdrawal
    status         TEXT NOT NULL DEFAULT 'posted',     -- posted|void
    gl_entry_id    UUID,
    idempotency_key TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     UUID,
    version        BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_bank_tx_idem UNIQUE (company_id, idempotency_key)
);

CREATE INDEX ix_bank_tx_account ON bank.transactions (company_id, account_id, tx_date);

-- RLS: bank rows are company-scoped.
ALTER TABLE bank.accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.accounts FORCE ROW LEVEL SECURITY;
ALTER TABLE bank.transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.transactions FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_bank_accounts" ON bank.accounts
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_bank_transactions" ON bank.transactions
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
