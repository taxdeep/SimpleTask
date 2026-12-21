-- +goose Up
-- A voided bank transaction keeps its row (status 'void') and points at the
-- reversing GL entry, so the register shows both and reconciliation can
-- leave the cancelled pair out.
ALTER TABLE bank.transactions
    ADD COLUMN void_entry_id UUID,
    ADD COLUMN voided_at     TIMESTAMPTZ,
    ADD COLUMN voided_by     UUID;

-- +goose Down
ALTER TABLE bank.transactions
    DROP COLUMN void_entry_id,
    DROP COLUMN voided_at,
    DROP COLUMN voided_by;
