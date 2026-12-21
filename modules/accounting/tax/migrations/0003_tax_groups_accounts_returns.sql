-- +goose Up
-- Sales tax, stage 2:
--   * each tax code names the GL accounts its tax goes to: sales_account (the
--     authority's payable, e.g. GST/HST collected, PST payable BC, QST
--     payable) and purchase_account (the recoverable part: GST/HST ITC, QST
--     ITR). Before, every tax went to 2200 / 1300 whatever the authority.
--   * group codes: one code made of several components (GST 5% + PST 7% in
--     BC, GST + QST in Quebec), as QuickBooks' combined rates and Sage's
--     "GP" codes, so one document line can carry both taxes.
--   * sales tax returns (GST34, QST, PST): what was filed, which journal
--     lines it covered, and the payment or refund that cleared it.
-- The defaults for existing companies (new accounts, group codes, account
-- mapping) are filled in by provision.EnsureTaxSetup at startup, inside each
-- company's scope, so row-level security applies as for any other write.

ALTER TABLE tax.codes
    ADD COLUMN sales_account    TEXT NOT NULL DEFAULT '',
    ADD COLUMN purchase_account TEXT NOT NULL DEFAULT '',
    ADD COLUMN is_group         BOOLEAN NOT NULL DEFAULT FALSE;

-- Components of a group code, in order. A component is a non-group code of
-- the same company.
CREATE TABLE tax.code_parts (
    company_id UUID NOT NULL,
    group_code TEXT NOT NULL,
    part_code  TEXT NOT NULL,
    seq        INT  NOT NULL,
    PRIMARY KEY (company_id, group_code, part_code)
);

-- One filed return. form: GST34 (GST/HST, CRA), QST (Revenu Québec) or PST
-- (a province, see jurisdiction). Amounts are base currency.
CREATE TABLE tax.returns (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id       UUID NOT NULL,
    form             TEXT NOT NULL,
    jurisdiction     TEXT NOT NULL DEFAULT '',
    period_start     DATE NOT NULL,
    period_end       DATE NOT NULL,
    status           TEXT NOT NULL DEFAULT 'filed',   -- filed | paid
    sales            NUMERIC(19,4) NOT NULL DEFAULT 0, -- line 101 / taxable sales
    output_tax       NUMERIC(19,4) NOT NULL DEFAULT 0, -- tax collected (103)
    input_tax        NUMERIC(19,4) NOT NULL DEFAULT 0, -- ITC / ITR (106)
    net_tax          NUMERIC(19,4) NOT NULL DEFAULT 0, -- output - input (109)
    prior_lines      INT NOT NULL DEFAULT 0,           -- lines dated before period_start
    filed_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    filed_by         UUID,
    payment_date     DATE,
    payment_account  TEXT NOT NULL DEFAULT '',
    payment_entry_id UUID,
    CONSTRAINT ck_tax_returns_period CHECK (period_end >= period_start),
    CONSTRAINT ck_tax_returns_status CHECK (status IN ('filed','paid'))
);
CREATE INDEX ix_tax_returns_form ON tax.returns (company_id, form, jurisdiction, period_end);

-- The tax journal lines a return covered: a line is reported once, so a late
-- entry dated in an already-filed period lands in the next return.
CREATE TABLE tax.return_lines (
    company_id UUID NOT NULL,
    return_id  UUID NOT NULL REFERENCES tax.returns (id) ON DELETE CASCADE,
    line_id    UUID NOT NULL,
    PRIMARY KEY (company_id, line_id)
);
CREATE INDEX ix_tax_return_lines_return ON tax.return_lines (return_id);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['code_parts','returns','return_lines'] LOOP
        EXECUTE format('ALTER TABLE tax.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE tax.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY "rls_tax_%s" ON tax.%I
                USING      (company_id = NULLIF(current_setting(''app.company_id'', true), '''')::UUID)
                WITH CHECK (company_id = NULLIF(current_setting(''app.company_id'', true), '''')::UUID)',
            t, t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE tax.return_lines;
DROP TABLE tax.returns;
DROP TABLE tax.code_parts;
ALTER TABLE tax.codes
    DROP COLUMN sales_account,
    DROP COLUMN purchase_account,
    DROP COLUMN is_group;
