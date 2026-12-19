-- +goose Up
-- platform schema: audit log, outbox, event inbox, attachments, sessions.
-- These tables back the cross-cutting capabilities in ADR 2.x / 4.x.

CREATE SCHEMA IF NOT EXISTS platform;

-- ── audit.log: append-only (ADR 2.5) ────────────────────────────────────────
CREATE TABLE platform.audit_log (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id   UUID NOT NULL,
    user_id      UUID,
    action       TEXT NOT NULL,           -- e.g. gl.journal.post
    entity       TEXT NOT NULL DEFAULT '', -- table name or resource
    entity_id    TEXT NOT NULL DEFAULT '',
    before       JSONB,
    after        JSONB,
    request_id   TEXT NOT NULL DEFAULT '',
    repair_ticket TEXT NOT NULL DEFAULT '', -- non-empty when written via repair mode
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ix_audit_company ON platform.audit_log (company_id, created_at DESC);

-- ── outbox: transactional event publishing (ADR 4.5) ────────────────────────
CREATE TABLE platform.outbox (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id  UUID NOT NULL,
    event_name  TEXT NOT NULL,           -- versioned, e.g. ar.invoice_posted.v1
    payload     JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    attempts    INT NOT NULL DEFAULT 0
);

CREATE INDEX ix_outbox_unpublished ON platform.outbox (created_at)
    WHERE published_at IS NULL;

-- ── event_inbox: consumer-side deduplication (ADR 4.5) ─────────────────────
CREATE TABLE platform.event_inbox (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    consumer   TEXT NOT NULL,            -- module name
    event_id   BIGINT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_event_inbox UNIQUE (consumer, event_id)
);

-- ── attachments: object storage metadata (ADR D13) ──────────────────────────
CREATE TABLE platform.attachments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL,
    sha256      TEXT NOT NULL,
    size_bytes  BIGINT NOT NULL,
    mime_type   TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    uploaded_by UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ux_attachments_sha UNIQUE (company_id, sha256)
);

-- ── sessions: server-side opaque tokens (ADR 认证) ──────────────────────────
CREATE TABLE platform.sessions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,      -- Argon2id hash of the opaque token
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX ix_sessions_user ON platform.sessions (user_id);

-- ── RLS on business-facing tables ──────────────────────────────────────────
-- audit_log and outbox are company-scoped; sessions are user-global and not
-- RLS. attachments are company-scoped.
-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['audit_log','outbox','attachments'] LOOP
        EXECUTE format('ALTER TABLE platform.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE platform.%I FORCE  ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS "rls_%s" ON platform.%I', t, t);
        EXECUTE format(
            'CREATE POLICY "rls_%s" ON platform.%I
                USING      (company_id = current_setting(%L)::UUID)
                WITH CHECK (company_id = current_setting(%L)::UUID)',
            t, t, 'app.company_id', 'app.company_id');
    END LOOP;
END $$;
-- +goose StatementEnd

-- ── audit.log is append-only: refuse UPDATE/DELETE ─────────────────────────
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform.fn_audit_append_only()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'platform.audit_log is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_audit_append_only ON platform.audit_log;
CREATE TRIGGER trg_audit_append_only
    BEFORE UPDATE OR DELETE ON platform.audit_log
    FOR EACH ROW
    EXECUTE FUNCTION platform.fn_audit_append_only();