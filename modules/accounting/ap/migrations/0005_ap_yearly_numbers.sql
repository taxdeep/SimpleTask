-- +goose Up
-- A document type may put the year in its numbers (INV-2026-00001) and start
-- again at 1 every year. Each year keeps its own counter, so a document dated
-- back into last year takes last year's next number.
ALTER TABLE ap.doc_sequences ADD COLUMN yearly BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE ap.doc_sequence_years (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,
    year        INT  NOT NULL CHECK (year BETWEEN 1000 AND 9999),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    PRIMARY KEY (company_id, doc_type, year),
    FOREIGN KEY (company_id, doc_type) REFERENCES ap.doc_sequences (company_id, doc_type) ON DELETE CASCADE
);

ALTER TABLE ap.doc_sequence_years ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.doc_sequence_years FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_ap_doc_sequence_years" ON ap.doc_sequence_years
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE ap.doc_sequence_years;
ALTER TABLE ap.doc_sequences DROP COLUMN yearly;
