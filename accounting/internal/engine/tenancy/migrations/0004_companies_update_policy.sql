-- +goose Up
-- The companies table had only SELECT and INSERT RLS policies, so an UPDATE
-- (e.g. switching the UI language) was silently blocked: it matched 0 rows and
-- the service reported "company not found". A member changing a company
-- attribute needs an UPDATE policy; the membership check happens in the service
-- layer before the UPDATE runs, so the policy itself stays permissive.
DROP POLICY IF EXISTS "rls_companies_update" ON tenancy.companies;
CREATE POLICY "rls_companies_update" ON tenancy.companies
    FOR UPDATE USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS "rls_companies_update" ON tenancy.companies;