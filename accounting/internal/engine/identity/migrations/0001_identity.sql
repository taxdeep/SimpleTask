-- +goose Up
-- identity schema: global login users. Sessions live in platform.sessions.
-- users are global and company-independent (ADR "多租户与多公司模型").

CREATE SCHEMA IF NOT EXISTS identity;

CREATE TABLE identity.users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    mfa_secret    TEXT NOT NULL DEFAULT '',
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       BIGINT NOT NULL DEFAULT 1
);

CREATE UNIQUE INDEX ux_identity_users_email ON identity.users (email);

-- No RLS: users are global; authentication happens before a company is chosen.