-- +goose Up
-- Business line phase BL-1 (docs/ui-design/business-lines/BL-01 §2.1–2.9):
-- vendor_ref / memo / source on bills, per-line and per-code tax amounts
-- for the detail view, payment account / reference / method / memo, and the
-- per-type number sequences. Every new column has a default, so existing
-- rows and existing API calls keep working.

ALTER TABLE ap.bills
    ADD COLUMN vendor_ref  TEXT NOT NULL DEFAULT '',
    ADD COLUMN memo        TEXT NOT NULL DEFAULT '',
    ADD COLUMN source_type TEXT,
    ADD COLUMN source_id   UUID;

ALTER TABLE ap.bill_lines
    ADD COLUMN tax_amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    ADD COLUMN source_line_id UUID;

-- Tax on a bill by tax component (for the detail and print views).
CREATE TABLE ap.bill_taxes (
    bill_id  UUID NOT NULL REFERENCES ap.bills (id),
    company_id  UUID NOT NULL,
    tax_code    TEXT NOT NULL,
    tax_type    TEXT NOT NULL DEFAULT '',
    amount      NUMERIC(19,4) NOT NULL DEFAULT 0,
    recoverable NUMERIC(19,4) NOT NULL DEFAULT 0,   -- ITC/ITR part of amount
    PRIMARY KEY (bill_id, tax_code)
);

-- Existing payments were all posted to the fixed cash account 1000.
ALTER TABLE ap.payments
    ADD COLUMN account_code TEXT NOT NULL DEFAULT '1000',
    ADD COLUMN reference    TEXT NOT NULL DEFAULT '',
    ADD COLUMN method       TEXT NOT NULL DEFAULT '',
    ADD COLUMN memo         TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT ck_ap_payments_method
        CHECK (method IN ('', 'cash', 'cheque', 'transfer', 'card', 'other'));

-- Document number sequences: number = prefix || lpad(next_no, digits, '0').
CREATE TABLE ap.doc_sequences (
    company_id  UUID NOT NULL,
    doc_type    TEXT NOT NULL,          -- bill | payment | vcredit | po
    prefix      TEXT NOT NULL,
    digits      INT  NOT NULL DEFAULT 6 CHECK (digits BETWEEN 1 AND 18),
    next_no     BIGINT NOT NULL DEFAULT 1 CHECK (next_no >= 1),
    PRIMARY KEY (company_id, doc_type)
);

CREATE INDEX ix_ap_bills_bill_date ON ap.bills (company_id, bill_date);
CREATE INDEX ix_ap_bills_due_date   ON ap.bills (company_id, due_date);
CREATE INDEX ix_ap_bill_lines_bill   ON ap.bill_lines (bill_id);
CREATE INDEX ix_ap_payments_date       ON ap.payments (company_id, payment_date);
CREATE INDEX ix_ap_payments_vendor    ON ap.payments (company_id, vendor_id);
CREATE INDEX ix_ap_alloc_payment_id    ON ap.payment_allocations (payment_id);

ALTER TABLE ap.bill_taxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.bill_taxes FORCE ROW LEVEL SECURITY;
ALTER TABLE ap.doc_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE ap.doc_sequences FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_ap_bill_taxes" ON ap.bill_taxes
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_ap_doc_sequences" ON ap.doc_sequences
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- +goose Down
DROP TABLE ap.doc_sequences;
DROP INDEX ap.ix_ap_alloc_payment_id;
DROP INDEX ap.ix_ap_payments_vendor;
DROP INDEX ap.ix_ap_payments_date;
DROP INDEX ap.ix_ap_bill_lines_bill;
DROP INDEX ap.ix_ap_bills_due_date;
DROP INDEX ap.ix_ap_bills_bill_date;
ALTER TABLE ap.payments
    DROP CONSTRAINT ck_ap_payments_method,
    DROP COLUMN memo, DROP COLUMN method, DROP COLUMN reference, DROP COLUMN account_code;
DROP TABLE ap.bill_taxes;
ALTER TABLE ap.bill_lines DROP COLUMN source_line_id, DROP COLUMN tax_amount;
ALTER TABLE ap.bills
    DROP COLUMN source_id, DROP COLUMN source_type, DROP COLUMN memo, DROP COLUMN vendor_ref;
