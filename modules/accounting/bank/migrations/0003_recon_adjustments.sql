-- +goose Up
-- Statement adjustments that the bank has already applied but the books have
-- not: service charges (bank fee, reduces the bank balance) and interest
-- earned (increases it). On completion each non-zero adjustment is posted to
-- GL as a real journal entry; the entry ids are kept for reversal when the
-- reconciliation is undone.

ALTER TABLE bank.reconciliations
    ADD COLUMN service_charge        NUMERIC(19,4) NOT NULL DEFAULT 0,
    ADD COLUMN service_charge_account TEXT NOT NULL DEFAULT '',
    ADD COLUMN interest_earned       NUMERIC(19,4) NOT NULL DEFAULT 0,
    ADD COLUMN interest_account      TEXT NOT NULL DEFAULT '',
    ADD COLUMN service_charge_entry_id UUID,
    ADD COLUMN interest_entry_id       UUID;

-- +goose Down
ALTER TABLE bank.reconciliations
    DROP COLUMN service_charge,
    DROP COLUMN service_charge_account,
    DROP COLUMN interest_earned,
    DROP COLUMN interest_account,
    DROP COLUMN service_charge_entry_id,
    DROP COLUMN interest_entry_id;
