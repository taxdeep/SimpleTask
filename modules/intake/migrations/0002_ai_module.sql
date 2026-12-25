-- +goose Up
-- The model, its limits and its usage are the AI module's now (v0.35, schema
-- ai, migrated before this one). The switch, the limit and the usage go there;
-- intake itself needs no switch: what it does without AI stays on the server.
-- The owner has to see every company's rows for this.
ALTER TABLE intake.settings  NO FORCE ROW LEVEL SECURITY;
ALTER TABLE intake.usage     NO FORCE ROW LEVEL SECURITY;
ALTER TABLE intake.documents NO FORCE ROW LEVEL SECURITY;
ALTER TABLE ai.companies     NO FORCE ROW LEVEL SECURITY;
ALTER TABLE ai.usage         NO FORCE ROW LEVEL SECURITY;

INSERT INTO ai.companies (company_id, enabled, monthly_tokens, updated_at, updated_by)
SELECT company_id, enabled, monthly_tokens, updated_at, updated_by FROM intake.settings
ON CONFLICT (company_id) DO NOTHING;

INSERT INTO ai.usage (company_id, purpose, ref, provider, model, input_tokens, output_tokens, created_at)
SELECT company_id, 'intake.' || purpose, COALESCE(document_id::text, ''), '', model, input_tokens, output_tokens, created_at
FROM intake.usage ORDER BY id;

UPDATE intake.documents SET error_code = CASE error_code
        WHEN 'intake.ai_off'        THEN 'ai.no_model'
        WHEN 'intake.limit_reached' THEN 'ai.limit_reached'
        ELSE 'ai.' || substr(error_code, length('intake.ai_') + 1) END
WHERE error_code LIKE 'intake.ai\_%' OR error_code = 'intake.limit_reached';

DROP TABLE intake.settings;
DROP TABLE intake.usage;

ALTER TABLE intake.documents FORCE ROW LEVEL SECURITY;
ALTER TABLE ai.companies     FORCE ROW LEVEL SECURITY;
ALTER TABLE ai.usage         FORCE ROW LEVEL SECURITY;

-- +goose Down
SELECT 1;
