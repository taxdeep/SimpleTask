-- +goose Up
-- A bank transaction may carry a sales tax code: the amount is then tax
-- included, and the posting splits out the tax (GST/HST/QST to their
-- accounts, PST into the expense), as QuickBooks' expenses and Sage's
-- payments do.
ALTER TABLE bank.transactions ADD COLUMN tax_code TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE bank.transactions DROP COLUMN tax_code;
