-- +goose Up
-- Bank documents get a number of their own, like invoices and bills: DEP- a
-- deposit of receipts, TRF- a transfer, BNK- any other bank entry. Voiding
-- keeps the number.
ALTER TABLE bank.transactions ADD COLUMN doc_no TEXT NOT NULL DEFAULT '';

CREATE TABLE bank.doc_sequences (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,
    prefix      TEXT NOT NULL,
    digits      INT  NOT NULL DEFAULT 6 CHECK (digits BETWEEN 1 AND 18),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    yearly      BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (company_id, doc_type)
);
CREATE TABLE bank.doc_sequence_years (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,
    year        INT  NOT NULL CHECK (year BETWEEN 1000 AND 9999),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    PRIMARY KEY (company_id, doc_type, year),
    FOREIGN KEY (company_id, doc_type) REFERENCES bank.doc_sequences (company_id, doc_type) ON DELETE CASCADE
);

ALTER TABLE bank.doc_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.doc_sequences FORCE ROW LEVEL SECURITY;
ALTER TABLE bank.doc_sequence_years ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.doc_sequence_years FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_bank_doc_sequences" ON bank.doc_sequences
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_bank_doc_sequence_years" ON bank.doc_sequence_years
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- Number what was recorded before, in date order. A sequence starts after
-- the largest number in use, so none has to be created here.
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        UPDATE bank.transactions t SET doc_no = n.doc_no
        FROM (SELECT id, CASE kind WHEN 'deposit' THEN 'DEP-' WHEN 'transfer' THEN 'TRF-' ELSE 'BNK-' END
                  || lpad(n::text, greatest(6, length(n::text)), '0') AS doc_no
              FROM (SELECT id, kind, row_number() OVER (PARTITION BY kind ORDER BY tx_date, created_at, id) AS n
                    FROM bank.transactions WHERE company_id = c.id) x) n
        WHERE t.id = n.id;
    END LOOP;
    PERFORM set_config('app.company_id', '', true);
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX ux_bank_tx_doc_no ON bank.transactions (company_id, doc_no) WHERE doc_no <> '';

-- +goose Down
DROP TABLE bank.doc_sequence_years;
DROP TABLE bank.doc_sequences;
ALTER TABLE bank.transactions DROP COLUMN doc_no;
