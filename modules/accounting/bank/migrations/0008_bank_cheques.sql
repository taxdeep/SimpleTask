-- +goose Up
-- Cheque numbers belong to a bank account, not to a document type: vendor
-- payments, payroll and other withdrawals write cheques from the same book.
-- Every number used is registered here once; a voided cheque keeps its number.

CREATE TABLE bank.cheques (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id    UUID NOT NULL,
    -- gl.accounts row the cheque is drawn on. The ledger account, not
    -- bank.accounts: a payment may also be made from the default cash account.
    gl_account_id UUID NOT NULL,
    -- As typed ("000355"); number_no is what counts for duplicates.
    number        TEXT NOT NULL,
    number_no     BIGINT NOT NULL CHECK (number_no >= 1),
    -- What the cheque was written by: an AP payment, a bank withdrawal, a pay
    -- run, or nothing (spoiled). doc_id is that document.
    source        TEXT NOT NULL,
    doc_id        UUID,
    -- The entry that takes the cheque out of the account. A pay cheque has
    -- none until the bank page records it leaving.
    gl_entry_id   UUID,
    payee         TEXT NOT NULL DEFAULT '',
    amount        NUMERIC(19,4),
    currency      TEXT NOT NULL DEFAULT '',
    cheque_date   DATE NOT NULL,
    memo          TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'issued',
    voided_at     TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    UUID,
    CONSTRAINT ck_bank_cheques_source CHECK (source IN ('ap', 'bank', 'payroll', 'spoiled')),
    CONSTRAINT ck_bank_cheques_doc CHECK ((source = 'spoiled') = (doc_id IS NULL)),
    CONSTRAINT ck_bank_cheques_status CHECK (status IN ('issued', 'void')),
    CONSTRAINT ux_bank_cheques_no UNIQUE (company_id, gl_account_id, number_no)
);
CREATE INDEX ix_bank_cheques_doc ON bank.cheques (company_id, source, doc_id);
CREATE INDEX ix_bank_cheques_entry ON bank.cheques (gl_entry_id);

CREATE TABLE bank.cheque_books (
    company_id    UUID NOT NULL,
    gl_account_id UUID NOT NULL,
    next_no       BIGINT NOT NULL CHECK (next_no >= 1),
    -- Width the next number is shown with: "000356" is 6.
    digits        INT NOT NULL DEFAULT 1 CHECK (digits BETWEEN 1 AND 12),
    PRIMARY KEY (company_id, gl_account_id)
);

ALTER TABLE bank.cheques ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.cheques FORCE ROW LEVEL SECURITY;
ALTER TABLE bank.cheque_books ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank.cheque_books FORCE ROW LEVEL SECURITY;
CREATE POLICY "rls_bank_cheques" ON bank.cheques
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
CREATE POLICY "rls_bank_cheque_books" ON bank.cheque_books
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);

-- Register the vendor payments already made by cheque. A number used twice
-- keeps one row, the payment that still stands first.
-- +goose StatementBegin
DO $$
DECLARE c RECORD;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL OR to_regclass('ap.payments') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        INSERT INTO bank.cheques (company_id, gl_account_id, number, number_no, source, doc_id,
                                  gl_entry_id, payee, amount, currency, cheque_date, memo, status,
                                  voided_at, created_at, created_by)
        SELECT p.company_id, a.id, btrim(p.reference), btrim(p.reference)::bigint, 'ap', p.id,
               p.gl_entry_id, COALESCE(v.name, ''), p.amount, p.currency, p.payment_date, p.memo,
               CASE p.status WHEN 'void' THEN 'void' ELSE 'issued' END,
               p.voided_at, p.created_at, p.created_by
        FROM ap.payments p
        JOIN gl.accounts a ON a.company_id = p.company_id AND a.code = p.account_code AND a.type = 'asset'
        LEFT JOIN parties.parties v ON v.id = p.vendor_id
        WHERE p.company_id = c.id AND p.method = 'cheque'
          AND btrim(p.reference) ~ '^[0-9]{1,12}$' AND btrim(p.reference) !~ '^0+$'
        ORDER BY (p.status = 'void'), p.payment_date, p.created_at
        ON CONFLICT DO NOTHING;
        INSERT INTO bank.cheque_books (company_id, gl_account_id, next_no, digits)
        SELECT DISTINCT ON (gl_account_id) company_id, gl_account_id, number_no + 1, length(number)
        FROM bank.cheques WHERE company_id = c.id
        ORDER BY gl_account_id, number_no DESC;
    END LOOP;
    PERFORM set_config('app.company_id', '', true);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE bank.cheque_books;
DROP TABLE bank.cheques;
