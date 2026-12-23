-- +goose Up
-- The bank account (GL code) the cheques of a run are written on; '' when
-- not chosen, then their numbers are not registered.
ALTER TABLE payroll.runs ADD COLUMN cheque_account TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE payroll.runs DROP COLUMN cheque_account;
