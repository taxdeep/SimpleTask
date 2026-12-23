-- +goose Up
-- A pay run is numbered when it is first finalized: PR-2026-001, by the year
-- of its pay date. A draft has no number, so throwing one away leaves no
-- gap; a run that was finalized, reopened and then dropped is kept as void.
ALTER TABLE payroll.runs ADD COLUMN run_no TEXT NOT NULL DEFAULT '';
ALTER TABLE payroll.runs DROP CONSTRAINT runs_status_check;
ALTER TABLE payroll.runs ADD CONSTRAINT runs_status_check CHECK (status IN ('draft', 'finalized', 'void'));

CREATE TABLE payroll.doc_sequences (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,
    prefix      TEXT NOT NULL,
    digits      INT  NOT NULL DEFAULT 3 CHECK (digits BETWEEN 1 AND 18),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    yearly      BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (company_id, doc_type)
);
CREATE TABLE payroll.doc_sequence_years (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,
    year        INT  NOT NULL CHECK (year BETWEEN 1000 AND 9999),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    PRIMARY KEY (company_id, doc_type, year),
    FOREIGN KEY (company_id, doc_type) REFERENCES payroll.doc_sequences (company_id, doc_type) ON DELETE CASCADE
);

ALTER TABLE payroll.doc_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.doc_sequences FORCE ROW LEVEL SECURITY;
ALTER TABLE payroll.doc_sequence_years ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll.doc_sequence_years FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_payroll_doc_sequences" ON payroll.doc_sequences
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_payroll_doc_sequence_years" ON payroll.doc_sequence_years
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- Number the runs finalized before, in pay-date order.
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE payroll.runs t SET run_no = n.run_no
        FROM (SELECT id, 'PR-' || y || '-' || lpad(n::text, greatest(3, length(n::text)), '0') AS run_no
              FROM (SELECT id, EXTRACT(YEAR FROM pay_date)::int AS y, row_number() OVER (
                        PARTITION BY EXTRACT(YEAR FROM pay_date) ORDER BY pay_date, finalized_at, id) AS n
                    FROM payroll.runs WHERE company_id = c.id AND status = 'finalized') x) n
        WHERE t.id = n.id;
    END LOOP;
    PERFORM set_config('app.company_id', '', true);
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX ux_payroll_runs_no ON payroll.runs (company_id, run_no) WHERE run_no <> '';

-- +goose Down
DROP TABLE payroll.doc_sequence_years;
DROP TABLE payroll.doc_sequences;
DELETE FROM payroll.runs WHERE status = 'void';
ALTER TABLE payroll.runs DROP CONSTRAINT runs_status_check;
ALTER TABLE payroll.runs ADD CONSTRAINT runs_status_check CHECK (status IN ('draft', 'finalized'));
ALTER TABLE payroll.runs DROP COLUMN run_no;
