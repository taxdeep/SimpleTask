-- +goose Up
-- The sales tax returns and the tax code maintenance look journal lines up by
-- tax code (which lines a return covers, whether a code is in use).
CREATE INDEX ix_gl_lines_tax_code ON gl.journal_lines (company_id, tax_code)
    WHERE tax_code <> '';

-- +goose Down
DROP INDEX gl.ix_gl_lines_tax_code;
