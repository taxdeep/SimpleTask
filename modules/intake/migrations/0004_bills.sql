-- +goose Up
-- Vendor bills (v0.37). A document is a statement or a bill; a bill has one
-- row here instead of lines.
ALTER TABLE intake.documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE intake.documents ADD CONSTRAINT documents_kind_check CHECK (kind IN ('statement', 'bill'));

CREATE TABLE intake.bills (
    document_id UUID PRIMARY KEY REFERENCES intake.documents (id) ON DELETE CASCADE,
    company_id  UUID NOT NULL,
    -- What was read, checked for form, with the accounts the model proposed.
    -- What will be posted is worked out from it and the books each time.
    read        JSONB NOT NULL,
    action_id   UUID,                       -- ai.actions: the proposal that waits, or was approved
    posted_kind TEXT NOT NULL DEFAULT '',
    posted_id   UUID,
    posted_no   TEXT NOT NULL DEFAULT '',
    entry_id    UUID,
    posted_at   TIMESTAMPTZ,
    posted_by   UUID,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_intake_bills_entry ON intake.bills (company_id, entry_id) WHERE entry_id IS NOT NULL;

-- Which vendor a name printed on bills belongs to, once a person said so.
CREATE TABLE intake.vendor_names (
    company_id UUID NOT NULL,
    name       TEXT NOT NULL,               -- normalized: capitals, no punctuation
    vendor_id  UUID NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by UUID,
    PRIMARY KEY (company_id, name)
);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['bills', 'vendor_names'] LOOP
        EXECUTE format('ALTER TABLE intake.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE intake.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY "rls_intake_%s" ON intake.%I
                USING      (company_id = current_setting(%L)::UUID)
                WITH CHECK (company_id = current_setting(%L)::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE intake.bills;
DROP TABLE intake.vendor_names;
DELETE FROM intake.documents WHERE kind = 'bill';
ALTER TABLE intake.documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE intake.documents ADD CONSTRAINT documents_kind_check CHECK (kind IN ('statement'));
