-- +goose Up
-- tax schema: consumption tax codes (GST/HST/PST/QST) and their recoverability.
-- Recoverable vs non-recoverable is the core Canadian distinction:
-- GST/HST/QST are generally recoverable (ITC/ITR), PST/RST are not (NONE).

CREATE SCHEMA IF NOT EXISTS tax;

CREATE TABLE tax.codes (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id           UUID NOT NULL,
    code                 TEXT NOT NULL,
    name                 TEXT NOT NULL,
    tax_type             TEXT NOT NULL,           -- GST|HST|PST|RST|QST
    jurisdiction         TEXT NOT NULL,           -- CRA|BC|SK|MB|QC
    rate                 NUMERIC(10,4) NOT NULL,  -- e.g. 0.05 (5%)
    is_compound          BOOLEAN NOT NULL DEFAULT FALSE, -- false: on pre-tax base
    recoverable_pct      NUMERIC(10,4) NOT NULL DEFAULT 0, -- 0..1; PST always 0
    creditable_mechanism TEXT NOT NULL DEFAULT 'NONE',    -- ITC|ITR|NONE|SELF_ASSESS|REBATE
    reporting_form       TEXT NOT NULL DEFAULT 'GST34',   -- GST34|QST|PST
    effective_from       DATE,
    effective_to         DATE,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by           UUID,
    version              BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ux_tax_codes_code UNIQUE (company_id, code)
);

-- RLS: tax codes are company-scoped.
ALTER TABLE tax.codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE tax.codes FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_tax_codes" ON tax.codes
    USING (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);