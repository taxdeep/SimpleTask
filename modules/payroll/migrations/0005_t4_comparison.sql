-- +goose Up
-- The T4 figures of another payroll system for a year, typed in to be checked
-- against the ones worked out here. Nothing is filed from them.
CREATE TABLE payroll.t4_comparisons (
    company_id UUID   NOT NULL,
    tax_year   INT    NOT NULL,
    data       JSONB  NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by UUID,
    version    BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (company_id, tax_year)
);
ALTER TABLE payroll.t4_comparisons ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.t4_comparisons FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_payroll_t4_comparisons" ON payroll.t4_comparisons
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE IF EXISTS payroll.t4_comparisons;
