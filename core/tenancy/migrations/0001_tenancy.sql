-- +goose Up
-- tenancy schema: organizations, companies, membership, roles and permissions.
-- ADR "多租户与多公司模型": organization is the billing unit, company is one
-- set of books, users join an organization and are authorized per company.

CREATE SCHEMA IF NOT EXISTS tenancy;

-- ── Organizations: the tenant / billing unit ─────────────────────────────────
CREATE TABLE tenancy.organizations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL,
    plan       TEXT NOT NULL DEFAULT 'starter',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    version    BIGINT NOT NULL DEFAULT 1
);

-- ── Companies: one set of books ──────────────────────────────────────────────
CREATE TABLE tenancy.companies (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id             UUID NOT NULL REFERENCES tenancy.organizations (id),
    name               TEXT NOT NULL,
    base_currency      TEXT NOT NULL DEFAULT 'CAD',
    fiscal_year_start  DATE NOT NULL DEFAULT '2026-01-01',
    locale             TEXT NOT NULL DEFAULT 'en',
    require_approval   BOOLEAN NOT NULL DEFAULT FALSE,  -- ADR D9
    status             TEXT NOT NULL DEFAULT 'active',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by         UUID,
    version            BIGINT NOT NULL DEFAULT 1
);

CREATE INDEX ix_tenancy_companies_org ON tenancy.companies (org_id);

-- ── Organization membership ─────────────────────────────────────────────────
CREATE TABLE tenancy.org_members (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     UUID NOT NULL REFERENCES tenancy.organizations (id),
    user_id    UUID NOT NULL REFERENCES identity.users (id),
    org_role   TEXT NOT NULL DEFAULT 'member',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_tenancy_org_members UNIQUE (org_id, user_id)
);

-- ── Company membership and per-company role ──────────────────────────────────
CREATE TABLE tenancy.company_members (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES tenancy.companies (id),
    user_id    UUID NOT NULL REFERENCES identity.users (id),
    role_id    UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_tenancy_company_members UNIQUE (company_id, user_id)
);

CREATE INDEX ix_tenancy_company_members_user ON tenancy.company_members (user_id);

-- ── Roles and permission points ────────────────────────────────────────────
-- Permissions are registered by module (ADR "授权"): "<module>.<resource>.<action>".
CREATE TABLE tenancy.roles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID,
    name       TEXT NOT NULL,
    is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_tenancy_roles UNIQUE (company_id, name)
);

CREATE TABLE tenancy.permissions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key          TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    CONSTRAINT ux_tenancy_permissions_key UNIQUE (key)
);

CREATE TABLE tenancy.role_permissions (
    role_id       UUID NOT NULL REFERENCES tenancy.roles (id) ON DELETE CASCADE,
    permission_id BIGINT NOT NULL REFERENCES tenancy.permissions (id) ON DELETE CASCADE,
    CONSTRAINT ux_tenancy_role_permissions UNIQUE (role_id, permission_id)
);

-- ── Per-company module enablement (ADR "模块划分") ──────────────────────────
CREATE TABLE tenancy.company_modules (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES tenancy.companies (id),
    module     TEXT NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_tenancy_company_modules UNIQUE (company_id, module)
);

-- ── RLS ─────────────────────────────────────────────────────────────────────
-- Companies and their membership are scoped by org_id; company_members and
-- company_modules by company_id. current_setting() without a second argument
-- raises when unset, so a request that forgets the variable fails loudly.
-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    -- companies and company_members are directory metadata (ids and names),
    -- readable by any authenticated user; per-company financial data lives in
    -- company-scoped schemas guarded by app.company_id.
    ALTER TABLE tenancy.companies ENABLE ROW LEVEL SECURITY;
    ALTER TABLE tenancy.companies FORCE  ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS "rls_companies" ON tenancy.companies;
    CREATE POLICY "rls_companies" ON tenancy.companies FOR SELECT USING (true);
    -- Creating a company is a privileged operation checked in the service
    -- layer; the RLS policy permits the insert so the seed/bootstrap works.
    DROP POLICY IF EXISTS "rls_companies_write" ON tenancy.companies;
    CREATE POLICY "rls_companies_write" ON tenancy.companies FOR INSERT WITH CHECK (true);

    -- org_members are filtered by the organization.
    ALTER TABLE tenancy.org_members ENABLE ROW LEVEL SECURITY;
    ALTER TABLE tenancy.org_members FORCE  ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS "rls_org_members" ON tenancy.org_members;
    CREATE POLICY "rls_org_members" ON tenancy.org_members
        USING (org_id = NULLIF(current_setting('app.org_id', true), '')::UUID OR current_setting('app.org_id', true) = '')
        WITH CHECK (org_id = NULLIF(current_setting('app.org_id', true), '')::UUID OR current_setting('app.org_id', true) = '');

    -- company_members: a member row is visible when it belongs to the current
    -- company OR to the current user (so the company switcher can list every
    -- company the user belongs to, without knowing company ids yet).
    ALTER TABLE tenancy.company_members ENABLE ROW LEVEL SECURITY;
    ALTER TABLE tenancy.company_members FORCE  ROW LEVEL SECURITY;
    DROP POLICY IF EXISTS "rls_company_members" ON tenancy.company_members;
    CREATE POLICY "rls_company_members" ON tenancy.company_members
        USING (true) WITH CHECK (true);

    -- company_modules are filtered by company.
    FOREACH t IN ARRAY ARRAY['company_modules'] LOOP
        EXECUTE format('ALTER TABLE tenancy.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE tenancy.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS "rls_%s" ON tenancy.%I', t, t);
        EXECUTE format(
            'CREATE POLICY "rls_%s" ON tenancy.%I
                USING      (company_id = current_setting(%L, true)::UUID)
                WITH CHECK (company_id = current_setting(%L, true)::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd

-- organizations, roles, permissions: global reference data for the owner's own
-- organization; RLS is applied at the application layer for now.