-- +goose Up
CREATE TABLE tenancy.companies (
    id            uuid PRIMARY KEY,
    name          text NOT NULL,
    base_currency char(3) NOT NULL
);

ALTER TABLE tenancy.companies ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenancy.companies FORCE ROW LEVEL SECURITY;
CREATE POLICY company_isolation ON tenancy.companies
    USING (id = platform.current_company())
    WITH CHECK (id = platform.current_company());

GRANT SELECT, INSERT, UPDATE ON tenancy.companies TO app_user;

-- +goose Down
DROP TABLE tenancy.companies;
