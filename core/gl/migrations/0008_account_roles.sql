-- +goose Up
-- System account roles (the Sage 50 "integration accounts"): which account
-- plays each role the modules post to, instead of hard-coded codes. One row
-- per (company, role); the role names and their default codes live in
-- glapi (roles.go). Rows are filled by provision.EnsureRoles at company
-- creation and on every start, from the account at the role's default code.
CREATE TABLE gl.account_roles (
    company_id UUID NOT NULL,
    role       TEXT NOT NULL,
    account_id UUID NOT NULL REFERENCES gl.accounts (id),
    PRIMARY KEY (company_id, role)
);
CREATE INDEX ix_gl_account_roles_account ON gl.account_roles (company_id, account_id);

ALTER TABLE gl.account_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE gl.account_roles FORCE  ROW LEVEL SECURITY;
CREATE POLICY "rls_account_roles" ON gl.account_roles
    USING      (company_id = current_setting('app.company_id')::UUID)
    WITH CHECK (company_id = current_setting('app.company_id')::UUID);

-- +goose Down
DROP TABLE IF EXISTS gl.account_roles;
