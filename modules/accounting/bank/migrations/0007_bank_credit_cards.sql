-- +goose Up
-- Credit cards (credit card plan, v0.16): a bank account of kind
-- 'credit_card' is backed by a LIABILITY gl account (2010–2099) instead of an
-- asset. Every amount stays signed from the ledger's side (+ debit: a payment
-- or refund on a card, - credit: a charge), so posting, voiding, transfers and
-- reconciliation are shared; only the screens show a card's balance as the
-- amount owed.

ALTER TABLE bank.accounts
    ADD COLUMN kind          TEXT NOT NULL DEFAULT 'bank',
    ADD COLUMN credit_limit  NUMERIC(19,4) NOT NULL DEFAULT 0,
    -- Day of the month the card's statement is cut (1–31, NULL unknown):
    -- the default statement date of the first reconciliation.
    ADD COLUMN statement_day SMALLINT,
    ADD CONSTRAINT ck_bank_accounts_kind CHECK (kind IN ('bank', 'credit_card')),
    ADD CONSTRAINT ck_bank_accounts_limit CHECK (credit_limit >= 0),
    ADD CONSTRAINT ck_bank_accounts_statement_day CHECK (statement_day BETWEEN 1 AND 31);

-- +goose Down
ALTER TABLE bank.accounts
    DROP CONSTRAINT ck_bank_accounts_statement_day,
    DROP CONSTRAINT ck_bank_accounts_limit,
    DROP CONSTRAINT ck_bank_accounts_kind,
    DROP COLUMN statement_day,
    DROP COLUMN credit_limit,
    DROP COLUMN kind;
