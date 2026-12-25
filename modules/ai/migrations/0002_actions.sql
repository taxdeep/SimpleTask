-- +goose Up
-- What models asked for and what became of it (v0.37). A row is the record of
-- one action: what was proposed, what a person approved, what it made.
CREATE TABLE ai.actions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seq          BIGINT GENERATED ALWAYS AS IDENTITY,
    company_id   UUID NOT NULL,
    action       TEXT NOT NULL,
    level        TEXT NOT NULL CHECK (level IN ('read', 'draft', 'post')),
    status       TEXT NOT NULL CHECK (status IN (
                     'proposed',   -- waits for a person
                     'done',       -- ran; for level post: approved by decided_by
                     'failed',     -- a lookup or draft that did not work
                     'closed',     -- nobody approved it
                     'undone')),   -- what it did was taken back
    purpose      TEXT NOT NULL DEFAULT '',
    model        TEXT NOT NULL DEFAULT '',
    ref          TEXT NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    input        JSONB NOT NULL,          -- as the model proposed it
    approved     JSONB,                   -- as the person approved it
    made_kind    TEXT NOT NULL DEFAULT '',
    made_id      TEXT NOT NULL DEFAULT '',
    made_no      TEXT NOT NULL DEFAULT '',
    entry_id     UUID,
    -- The last attempt that did not go through, or why it was closed.
    error_code   TEXT NOT NULL DEFAULT '',
    error_text   TEXT NOT NULL DEFAULT '',
    asked_by     UUID,                    -- whom the model worked for
    decided_by   UUID,                    -- who approved, closed or undid it
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at   TIMESTAMPTZ
);
CREATE INDEX ix_ai_actions_list ON ai.actions (company_id, seq DESC);

ALTER TABLE ai.actions ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.actions FORCE  ROW LEVEL SECURITY;
CREATE POLICY "rls_ai_actions" ON ai.actions
    USING      (company_id = NULLIF(current_setting('app.company_id', true), '')::UUID)
    WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::UUID);

-- A record stays: it is never deleted, and what was proposed and approved is
-- never changed afterwards.
-- +goose StatementBegin
CREATE FUNCTION ai.keep_actions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'ai.actions is a record and cannot be deleted';
    END IF;
    IF (NEW.company_id, NEW.action, NEW.level, NEW.purpose, NEW.model, NEW.ref, NEW.summary, NEW.input, NEW.created_at)
           IS DISTINCT FROM (OLD.company_id, OLD.action, OLD.level, OLD.purpose, OLD.model, OLD.ref, OLD.summary, OLD.input, OLD.created_at)
       OR NEW.asked_by IS DISTINCT FROM OLD.asked_by
       OR OLD.approved IS NOT NULL AND NEW.approved IS DISTINCT FROM OLD.approved
       OR NEW.status <> OLD.status AND NOT (OLD.status = 'proposed' OR OLD.status = 'done' AND NEW.status = 'undone')
       OR OLD.status <> 'proposed' AND (NEW.made_kind, NEW.made_id, NEW.made_no) IS DISTINCT FROM (OLD.made_kind, OLD.made_id, OLD.made_no) THEN
        RAISE EXCEPTION 'what an AI action proposed and what was approved cannot be changed';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER keep_actions BEFORE UPDATE OR DELETE ON ai.actions
    FOR EACH ROW EXECUTE FUNCTION ai.keep_actions();

-- +goose Down
DROP TABLE ai.actions;
DROP FUNCTION ai.keep_actions();
