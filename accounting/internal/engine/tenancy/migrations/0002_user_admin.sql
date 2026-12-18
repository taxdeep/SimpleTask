-- +goose Up
-- User and company administration: a global sysadmin flag, plus a readable
-- per-company role so one user can hold a different role in each company
-- (user A = admin in company B, accountant in company A).
--
-- The original company_members.role_id pointed at tenancy.roles, but no code
-- path ever wrote it, so every membership resolved to the fallback 'member'.
-- Storing the role name directly keeps the membership row self-describing and
-- lets the check constraint pin the allowed values.

-- 1. Mark a user as a system administrator (cross-organization).
ALTER TABLE identity.users
    ADD COLUMN is_sysadmin BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN identity.users.is_sysadmin IS
    'System administrator: may create companies and users and assign roles in any company.';

-- 2. Per-company role name. Replaces the unused role_id FK.
ALTER TABLE tenancy.company_members DROP COLUMN IF EXISTS role_id;

ALTER TABLE tenancy.company_members
    ADD COLUMN role TEXT NOT NULL DEFAULT 'viewer';

ALTER TABLE tenancy.company_members
    ADD CONSTRAINT ck_company_members_role
    CHECK (role IN ('owner', 'admin', 'accountant', 'viewer'));

CREATE INDEX ix_tenancy_company_members_role
    ON tenancy.company_members (company_id, role);

COMMENT ON COLUMN tenancy.company_members.role IS
    'Role within this company: owner | admin | accountant | viewer.';

-- +goose Down
DROP INDEX IF EXISTS tenancy.ix_tenancy_company_members_role;
ALTER TABLE tenancy.company_members DROP CONSTRAINT IF EXISTS ck_company_members_role;
ALTER TABLE tenancy.company_members DROP COLUMN IF EXISTS role;
ALTER TABLE tenancy.company_members ADD COLUMN role_id UUID;
ALTER TABLE identity.users DROP COLUMN IF EXISTS is_sysadmin;