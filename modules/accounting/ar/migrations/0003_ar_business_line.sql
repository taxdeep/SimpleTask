-- +goose Up
-- Business line phase BL-1 (docs/ui-design/business-lines/BL-01 §2.1–2.9):
-- reference / memo / source on invoices, per-line and per-code tax amounts
-- for the detail view, receipt account / reference / method / memo, and the
-- per-type number sequences. Every new column has a default, so existing
-- rows and existing API calls keep working.

ALTER TABLE ar.invoices
    ADD COLUMN reference   TEXT NOT NULL DEFAULT '',
    ADD COLUMN memo        TEXT NOT NULL DEFAULT '',
    ADD COLUMN source_type TEXT,
    ADD COLUMN source_id   UUID;

ALTER TABLE ar.invoice_lines
    ADD COLUMN tax_amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    ADD COLUMN source_line_id UUID;

-- Tax on an invoice by tax component (for the detail and print views).
CREATE TABLE ar.invoice_taxes (
    invoice_id  UUID NOT NULL REFERENCES ar.invoices (id),
    company_id  UUID NOT NULL,
    tax_code    TEXT NOT NULL,
    tax_type    TEXT NOT NULL DEFAULT '',
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (invoice_id, tax_code)
);

-- Existing receipts were all posted to the fixed cash account 1000.
ALTER TABLE ar.payments
    ADD COLUMN account_code TEXT NOT NULL DEFAULT '1000',
    ADD COLUMN reference    TEXT NOT NULL DEFAULT '',
    ADD COLUMN method       TEXT NOT NULL DEFAULT '',
    ADD COLUMN memo         TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT ck_ar_payments_method
        CHECK (method IN ('', 'cash', 'cheque', 'transfer', 'card', 'other'));

-- Document number sequences: number = prefix || lpad(next_no, digits, '0').
CREATE TABLE ar.doc_sequences (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,          -- invoice | receipt | credit | quote | so
    prefix      TEXT NOT NULL,
    digits      INT  NOT NULL DEFAULT 6 CHECK (digits BETWEEN 1 AND 18),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    PRIMARY KEY (company_id, doc_type)
);

CREATE INDEX ix_ar_invoices_issue_date ON ar.invoices (company_id, issue_date);
CREATE INDEX ix_ar_invoices_due_date   ON ar.invoices (company_id, due_date);
CREATE INDEX ix_ar_invoice_lines_inv   ON ar.invoice_lines (invoice_id);
CREATE INDEX ix_ar_payments_date       ON ar.payments (company_id, payment_date);
CREATE INDEX ix_ar_payments_contact    ON ar.payments (company_id, contact_id);
CREATE INDEX ix_ar_alloc_payment_id    ON ar.payment_allocations (payment_id);

ALTER TABLE ar.invoice_taxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.invoice_taxes FORCE ROW LEVEL SECURITY;
ALTER TABLE ar.doc_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE ar.doc_sequences FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ar_invoice_taxes" ON ar.invoice_taxes
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ar_doc_sequences" ON ar.doc_sequences
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE ar.doc_sequences;
DROP INDEX ar.ix_ar_alloc_payment_id;
DROP INDEX ar.ix_ar_payments_contact;
DROP INDEX ar.ix_ar_payments_date;
DROP INDEX ar.ix_ar_invoice_lines_inv;
DROP INDEX ar.ix_ar_invoices_due_date;
DROP INDEX ar.ix_ar_invoices_issue_date;
ALTER TABLE ar.payments
    DROP CONSTRAINT ck_ar_payments_method,
    DROP COLUMN memo, DROP COLUMN method, DROP COLUMN reference, DROP COLUMN account_code;
DROP TABLE ar.invoice_taxes;
ALTER TABLE ar.invoice_lines DROP COLUMN source_line_id, DROP COLUMN tax_amount;
ALTER TABLE ar.invoices
    DROP COLUMN source_id, DROP COLUMN source_type, DROP COLUMN memo, DROP COLUMN reference;
