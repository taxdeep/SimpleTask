-- +goose Up

-- Every RLS policy calls this. With the setting missing or empty the cast
-- fails, so a query outside InTx errors instead of silently returning nothing.
-- +goose StatementBegin
CREATE FUNCTION platform.current_company() RETURNS uuid
LANGUAGE sql STABLE
AS $$ SELECT current_setting('app.company_id')::uuid $$;
-- +goose StatementEnd

-- True only for the migration role with a repair ticket set (ADR 2.7).
-- session_user cannot be changed by SET ROLE, so the app role can never pass.
-- +goose StatementBegin
CREATE FUNCTION platform.repair_mode() RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT session_user = 'migrator'
       AND coalesce(current_setting('app.repair_ticket', true), '') <> ''
$$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION platform.current_company() TO app_user;
GRANT EXECUTE ON FUNCTION platform.repair_mode() TO app_user;

-- +goose Down
DROP FUNCTION platform.repair_mode();
DROP FUNCTION platform.current_company();
