-- +goose Up
-- gl.journal_lines.tax_code_id was declared UUID, but there is no tax-code
-- table in the gl schema to reference: tax codes live in the tax module and are
-- identified by a stable text code (GST5, PST7_BC, HST13_ON, ...). A UUID
-- column could never be populated by a module, and every posting that carried a
-- tax code failed with "invalid input syntax for type uuid". The column is
-- therefore re-typed as TEXT carrying the tax module's code.
ALTER TABLE gl.journal_lines DROP COLUMN tax_code_id;
ALTER TABLE gl.journal_lines ADD COLUMN tax_code TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN gl.journal_lines.tax_code IS
    'Tax code from the tax module (e.g. GST5); empty when the line carries no tax.';

-- +goose Down
ALTER TABLE gl.journal_lines DROP COLUMN tax_code;
ALTER TABLE gl.journal_lines ADD COLUMN tax_code_id UUID;