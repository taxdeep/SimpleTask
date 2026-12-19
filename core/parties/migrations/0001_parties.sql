-- +goose Up
-- parties schema: the people/organisations a company does business with.
-- AR invoices reference a customer, AP bills reference a vendor. A single
-- "party" may be both a customer and a vendor (type='both'), which is why the
-- type is a tag rather than a foreign key to two separate tables.
--
-- The AR/AP tables reference parties by UUID (ar.invoices.contact_id,
-- ap.bills.vendor_id). We add a soft FK by convention rather than a hard
-- constraint so the existing modules keep working without an ALTER.

CREATE SCHEMA IF NOT EXISTS parties;

CREATE TABLE parties.parties (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id   UUID NOT NULL,
    party_type   TEXT NOT NULL DEFAULT 'customer',  -- customer|vendor|both
    name         TEXT NOT NULL,
    email        TEXT NOT NULL DEFAULT '',
    phone        TEXT NOT NULL DEFAULT '',
    address      TEXT NOT NULL DEFAULT '',
    tax_reg_no   TEXT NOT NULL DEFAULT '',          -- GST/HST number, for invoices
    currency     TEXT NOT NULL DEFAULT 'CAD',
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    notes        TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   UUID,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT ck_parties_type CHECK (party_type IN ('customer','vendor','both'))
);

CREATE UNIQUE INDEX ux_parties_company_name ON parties.parties (company_id, name)
    WHERE is_active = TRUE;

-- RLS: parties are company-scoped.
ALTER TABLE parties.parties ENABLE ROW LEVEL SECURITY;
ALTER TABLE parties.parties FORCE ROW LEVEL SECURITY;

CREATE POLICY "rls_parties" ON parties.parties
    USING      (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true),'')::UUID);
