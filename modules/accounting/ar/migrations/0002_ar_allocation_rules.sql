-- +goose Up
-- Allocation (核销) rules, see internal/modules/settle. The service enforces
-- them under row locks; these constraints are the last line of defence.
ALTER TABLE ar.payment_allocations ADD COLUMN created_by UUID;
ALTER TABLE ar.payment_allocations
    ADD CONSTRAINT ck_ar_alloc_amount_positive CHECK (amount > 0);
CREATE INDEX ix_ar_alloc_invoice_id ON ar.payment_allocations (company_id, invoice_id);
ALTER TABLE ar.invoices
    ADD CONSTRAINT ck_ar_invoices_paid_range
    CHECK (amount_paid >= 0 AND (amount_paid = 0 OR amount_paid <= total));

-- +goose Down
ALTER TABLE ar.invoices DROP CONSTRAINT ck_ar_invoices_paid_range;
DROP INDEX ar.ix_ar_alloc_invoice_id;
ALTER TABLE ar.payment_allocations DROP CONSTRAINT ck_ar_alloc_amount_positive;
ALTER TABLE ar.payment_allocations DROP COLUMN created_by;
