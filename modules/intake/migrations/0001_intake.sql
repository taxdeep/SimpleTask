-- +goose Up
-- Intake (v0.34): statements uploaded, read, checked by a person and then
-- posted by the accounting modules. Nothing here is part of the books: it is
-- what was read, what was proposed and what became of it.
CREATE SCHEMA IF NOT EXISTS intake;

CREATE TABLE intake.settings (
    company_id     UUID PRIMARY KEY,
    enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    monthly_tokens BIGINT  NOT NULL DEFAULT 2000000 CHECK (monthly_tokens >= 0),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     UUID
);

CREATE TABLE intake.documents (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id    UUID NOT NULL,
    kind          TEXT NOT NULL DEFAULT 'statement' CHECK (kind IN ('statement')),
    file_name     TEXT NOT NULL,
    mime_type     TEXT NOT NULL,
    sha256        TEXT NOT NULL,
    size_bytes    BIGINT NOT NULL,
    storage_key   TEXT NOT NULL,
    attachment_id UUID,            -- platform.attachments; NULL once discarded
    status        TEXT NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued', 'reading', 'mapping', 'review', 'done', 'failed', 'discarded')),
    -- Why it failed, or what went wrong on the way to the review.
    error_code    TEXT NOT NULL DEFAULT '',
    error_detail  TEXT NOT NULL DEFAULT '',
    source        TEXT NOT NULL DEFAULT '' CHECK (source IN ('', 'csv', 'ofx', 'pdf_text', 'pdf_scan', 'image')),
    account_id    UUID,            -- bank.accounts
    account_hint  TEXT NOT NULL DEFAULT '',  -- last digits on the statement
    bank_name     TEXT NOT NULL DEFAULT '',
    currency      TEXT NOT NULL DEFAULT '',
    pages         INT  NOT NULL DEFAULT 0,
    period_start  DATE,
    period_end    DATE,
    -- Signed from the ledger's side: what a card owes is negative.
    opening       NUMERIC(20,4),
    closing       NUMERIC(20,4),
    layout        JSONB,           -- CSV: which column is what
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    UUID,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_intake_documents_file ON intake.documents (company_id, sha256) WHERE status <> 'discarded';
CREATE INDEX ix_intake_documents_list ON intake.documents (company_id, created_at DESC);

CREATE TABLE intake.lines (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id       UUID NOT NULL,
    document_id      UUID NOT NULL REFERENCES intake.documents (id) ON DELETE CASCADE,
    line_no          INT  NOT NULL,
    page             INT  NOT NULL DEFAULT 0,
    -- As read, or as corrected by a person.
    tx_date          DATE NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    amount           NUMERIC(20,4) NOT NULL CHECK (amount <> 0),  -- + into the account
    balance          NUMERIC(20,4),
    fitid            TEXT NOT NULL DEFAULT '',
    cheque_no        TEXT NOT NULL DEFAULT '',
    fingerprint      TEXT NOT NULL,
    seen             BOOLEAN NOT NULL DEFAULT TRUE,   -- the amount is in the document's own text
    read_confidence  NUMERIC(4,3),
    -- What the model proposed for it, kept apart from what is used.
    ai_account       TEXT NOT NULL DEFAULT '',
    ai_tax           TEXT NOT NULL DEFAULT '',
    ai_confidence    NUMERIC(4,3),
    status           TEXT NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'posted', 'existing', 'duplicate', 'skipped')),
    -- What it will be posted as.
    action           TEXT NOT NULL DEFAULT 'entry' CHECK (action IN ('entry', 'receipt', 'payment', 'transfer', 'deposit')),
    account_code     TEXT NOT NULL DEFAULT '',
    tax_code         TEXT NOT NULL DEFAULT '',
    splits           JSONB NOT NULL DEFAULT '[]',
    party_id         UUID,
    settle           JSONB NOT NULL DEFAULT '[]',
    receipt_lines    JSONB NOT NULL DEFAULT '[]',
    other_account_id UUID,
    suggested_by     TEXT NOT NULL DEFAULT '',   -- rule | ai | match | user
    reasons          JSONB NOT NULL DEFAULT '[]',
    ticked           BOOLEAN NOT NULL DEFAULT FALSE,
    tick_user        BOOLEAN NOT NULL DEFAULT FALSE,
    edited           BOOLEAN NOT NULL DEFAULT FALSE,
    force_new        BOOLEAN NOT NULL DEFAULT FALSE,  -- not the entry it looks like
    -- The ledger line it is (existing) or became (posted); the statement
    -- line it repeats (duplicate).
    ledger_line_id   UUID,
    ledger_entry_id  UUID,
    ledger_label     TEXT NOT NULL DEFAULT '',
    duplicate_of     UUID,
    posted_kind      TEXT NOT NULL DEFAULT '',
    posted_id        UUID,
    posted_no        TEXT NOT NULL DEFAULT '',
    posted_at        TIMESTAMPTZ,
    posted_by        UUID,
    post_seq         INT NOT NULL DEFAULT 0,     -- a taken back line posts under a new key
    error_code       TEXT NOT NULL DEFAULT '',
    error_text       TEXT NOT NULL DEFAULT '',
    UNIQUE (document_id, line_no)
);
CREATE INDEX ix_intake_lines_document ON intake.lines (document_id);
CREATE INDEX ix_intake_lines_fingerprint ON intake.lines (company_id, fingerprint);
CREATE INDEX ix_intake_lines_ledger ON intake.lines (company_id, ledger_line_id) WHERE ledger_line_id IS NOT NULL;
CREATE INDEX ix_intake_lines_entry ON intake.lines (company_id, ledger_entry_id) WHERE ledger_entry_id IS NOT NULL;

-- What a person approved for a merchant, used for its next lines.
CREATE TABLE intake.rules (
    company_id   UUID NOT NULL,
    merchant     TEXT NOT NULL,
    direction    TEXT NOT NULL CHECK (direction IN ('in', 'out')),
    account_code TEXT NOT NULL,
    tax_code     TEXT NOT NULL DEFAULT '',
    uses         INT  NOT NULL DEFAULT 1,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   UUID,
    PRIMARY KEY (company_id, merchant, direction)
);

-- Columns of the CSV files of an account, once a person set them.
CREATE TABLE intake.layouts (
    company_id UUID NOT NULL,
    signature  TEXT NOT NULL,
    layout     JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, signature)
);

CREATE TABLE intake.usage (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id    UUID NOT NULL,
    document_id   UUID,
    purpose       TEXT NOT NULL,
    model         TEXT NOT NULL,
    input_tokens  BIGINT NOT NULL,
    output_tokens BIGINT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_intake_usage_month ON intake.usage (company_id, created_at);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['settings', 'documents', 'lines', 'rules', 'layouts', 'usage'] LOOP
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
DROP SCHEMA IF EXISTS intake CASCADE;
