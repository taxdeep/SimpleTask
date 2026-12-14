-- +goose Up
CREATE TABLE audit.log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id uuid NOT NULL REFERENCES tenancy.companies (id),
    user_id    uuid,
    action     text NOT NULL,
    entity     text NOT NULL,
    entity_id  uuid,
    before     jsonb,
    after      jsonb,
    request_id text,
    at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_entity ON audit.log (company_id, entity, entity_id);

ALTER TABLE audit.log ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit.log FORCE ROW LEVEL SECURITY;
CREATE POLICY company_isolation ON audit.log
    USING (company_id = platform.current_company())
    WITH CHECK (company_id = platform.current_company());

-- Append-only twice over: the application role has no UPDATE or DELETE
-- privilege, and a trigger refuses them for every role.
GRANT SELECT, INSERT ON audit.log TO app_user;

-- +goose StatementBegin
CREATE FUNCTION audit.append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit: log is append-only' USING ERRCODE = 'AU001';
END $$;
-- +goose StatementEnd

CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON audit.log
    FOR EACH ROW EXECUTE FUNCTION audit.append_only();

-- +goose Down
DROP TABLE audit.log;
DROP FUNCTION audit.append_only();
