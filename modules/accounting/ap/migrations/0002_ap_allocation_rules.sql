-- +goose Up
-- Allocation (核销) rules, see internal/modules/settle. The service enforces
-- them under row locks; these constraints are the last line of defence.
ALTER TABLE ap.payment_allocations ADD COLUMN created_by UUID;
ALTER TABLE ap.payment_allocations
    ADD CONSTRAINT ck_ap_alloc_amount_positive CHECK (amount > 0);
CREATE INDEX ix_ap_alloc_bill_id ON ap.payment_allocations (company_id, bill_id);
ALTER TABLE ap.bills
    ADD CONSTRAINT ck_ap_bills_paid_range
    CHECK (amount_paid >= 0 AND (amount_paid = 0 OR amount_paid <= total));

-- +goose Down
ALTER TABLE ap.bills DROP CONSTRAINT ck_ap_bills_paid_range;
DROP INDEX ap.ix_ap_alloc_bill_id;
ALTER TABLE ap.payment_allocations DROP CONSTRAINT ck_ap_alloc_amount_positive;
ALTER TABLE ap.payment_allocations DROP COLUMN created_by;
