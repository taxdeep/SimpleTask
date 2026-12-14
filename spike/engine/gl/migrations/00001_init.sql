-- +goose Up

CREATE TABLE gl.accounts (
    id          uuid PRIMARY KEY,
    company_id  uuid NOT NULL REFERENCES tenancy.companies (id),
    code        text NOT NULL,
    name        text NOT NULL,
    type        text NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'income', 'expense')),
    is_postable boolean NOT NULL DEFAULT true,
    UNIQUE (company_id, code)
);

CREATE TABLE gl.periods (
    id          uuid PRIMARY KEY,
    company_id  uuid NOT NULL REFERENCES tenancy.companies (id),
    fiscal_year int  NOT NULL,
    period_no   int  NOT NULL,
    start_date  date NOT NULL,
    end_date    date NOT NULL,
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'locked', 'closed')),
    UNIQUE (company_id, fiscal_year, period_no)
);

CREATE TABLE gl.entry_counters (
    company_id  uuid   NOT NULL REFERENCES tenancy.companies (id),
    fiscal_year int    NOT NULL,
    last_no     bigint NOT NULL,
    PRIMARY KEY (company_id, fiscal_year)
);

CREATE TABLE gl.journal_entries (
    id              uuid PRIMARY KEY,
    company_id      uuid NOT NULL REFERENCES tenancy.companies (id),
    period_id       uuid NOT NULL REFERENCES gl.periods (id),
    fiscal_year     int  NOT NULL,
    entry_no        bigint,
    entry_date      date NOT NULL,
    entry_type      text NOT NULL CHECK (entry_type IN ('normal', 'adjusting', 'closing', 'reversal', 'opening')),
    status          text NOT NULL CHECK (status IN ('draft', 'submitted', 'posted')),
    idempotency_key text NOT NULL,
    source_module   text NOT NULL,
    source_id       text NOT NULL,
    reverses_id     uuid REFERENCES gl.journal_entries (id),
    memo            text NOT NULL DEFAULT '',
    posted_at       timestamptz,
    UNIQUE (company_id, idempotency_key),
    UNIQUE (company_id, fiscal_year, entry_no)
);
-- An entry can be reversed at most once.
CREATE UNIQUE INDEX journal_entries_reverses_once ON gl.journal_entries (reverses_id) WHERE reverses_id IS NOT NULL;

CREATE TABLE gl.journal_lines (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id  uuid NOT NULL REFERENCES tenancy.companies (id),
    entry_id    uuid NOT NULL REFERENCES gl.journal_entries (id),
    line_no     int  NOT NULL,
    account_id  uuid NOT NULL REFERENCES gl.accounts (id),
    currency    char(3) NOT NULL,
    fx_rate     numeric(20, 10) NOT NULL DEFAULT 1,
    debit       numeric(20, 4) NOT NULL DEFAULT 0 CHECK (debit >= 0),
    credit      numeric(20, 4) NOT NULL DEFAULT 0 CHECK (credit >= 0),
    base_debit  numeric(20, 4) NOT NULL DEFAULT 0 CHECK (base_debit >= 0),
    base_credit numeric(20, 4) NOT NULL DEFAULT 0 CHECK (base_credit >= 0),
    CHECK ((debit > 0 AND credit = 0) OR (credit > 0 AND debit = 0)),
    UNIQUE (entry_id, line_no)
);
CREATE INDEX journal_lines_ledger ON gl.journal_lines (company_id, account_id, entry_id);

CREATE TABLE gl.balances (
    company_id        uuid NOT NULL REFERENCES tenancy.companies (id),
    account_id        uuid NOT NULL REFERENCES gl.accounts (id),
    period_id         uuid NOT NULL REFERENCES gl.periods (id),
    currency          char(3) NOT NULL,
    debit_total       numeric(20, 4) NOT NULL DEFAULT 0,
    credit_total      numeric(20, 4) NOT NULL DEFAULT 0,
    base_debit_total  numeric(20, 4) NOT NULL DEFAULT 0,
    base_credit_total numeric(20, 4) NOT NULL DEFAULT 0,
    PRIMARY KEY (company_id, account_id, period_id, currency)
);

-- Row-level security: identical policy on every table.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['accounts', 'periods', 'entry_counters', 'journal_entries', 'journal_lines', 'balances'] LOOP
        EXECUTE format('ALTER TABLE gl.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE gl.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY company_isolation ON gl.%I USING (company_id = platform.current_company()) WITH CHECK (company_id = platform.current_company())', t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON gl.%I TO app_user', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- Entry header guard.
--  * INSERT: an entry can never be born posted.
--  * UPDATE/DELETE of a posted entry: rejected (immutability).
--  * The draft/submitted -> posted transition validates the whole entry ONCE:
--    numbered, at least two lines, balanced in base currency, period open.
-- +goose StatementBegin
CREATE FUNCTION gl.guard_entry() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    n int;
    d numeric;
    c numeric;
    p_status text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.status = 'posted' THEN
            RAISE EXCEPTION 'gl: an entry cannot be inserted as posted' USING ERRCODE = 'GL001';
        END IF;
        RETURN NEW;
    END IF;

    IF OLD.status = 'posted' THEN
        IF platform.repair_mode() THEN
            IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'gl: posted entry % is immutable', OLD.id USING ERRCODE = 'GL002';
    END IF;

    IF TG_OP = 'UPDATE' AND NEW.status = 'posted' THEN
        IF NEW.entry_no IS NULL THEN
            RAISE EXCEPTION 'gl: posted entry needs a number' USING ERRCODE = 'GL003';
        END IF;
        SELECT count(*), coalesce(sum(base_debit), 0), coalesce(sum(base_credit), 0)
          INTO n, d, c
          FROM gl.journal_lines WHERE entry_id = NEW.id;
        IF n < 2 THEN
            RAISE EXCEPTION 'gl: entry needs at least two lines' USING ERRCODE = 'GL004';
        END IF;
        IF d <> c THEN
            RAISE EXCEPTION 'gl: entry not balanced (debit %, credit %)', d, c USING ERRCODE = 'GL005';
        END IF;
        SELECT status INTO p_status FROM gl.periods WHERE id = NEW.period_id;
        IF p_status = 'closed' OR (p_status = 'locked' AND NEW.entry_type <> 'adjusting') THEN
            RAISE EXCEPTION 'gl: period is %', p_status USING ERRCODE = 'GL006';
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER guard_entry BEFORE INSERT OR UPDATE OR DELETE ON gl.journal_entries
    FOR EACH ROW EXECUTE FUNCTION gl.guard_entry();

-- Line guard: no writes of any kind to the lines of a posted entry, and lines
-- may only use postable accounts.
-- +goose StatementBegin
CREATE FUNCTION gl.guard_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    e_status text;
    postable boolean;
BEGIN
    SELECT status INTO e_status FROM gl.journal_entries
     WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.entry_id ELSE NEW.entry_id END;
    IF e_status = 'posted' AND NOT platform.repair_mode() THEN
        RAISE EXCEPTION 'gl: lines of a posted entry are immutable' USING ERRCODE = 'GL002';
    END IF;
    IF TG_OP <> 'DELETE' THEN
        SELECT is_postable INTO postable FROM gl.accounts WHERE id = NEW.account_id;
        IF NOT coalesce(postable, false) THEN
            RAISE EXCEPTION 'gl: account is not postable' USING ERRCODE = 'GL007';
        END IF;
    END IF;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER guard_line BEFORE INSERT OR UPDATE OR DELETE ON gl.journal_lines
    FOR EACH ROW EXECUTE FUNCTION gl.guard_line();

-- +goose Down
DROP TABLE gl.balances, gl.journal_lines, gl.journal_entries, gl.entry_counters, gl.periods, gl.accounts;
DROP FUNCTION gl.guard_line();
DROP FUNCTION gl.guard_entry();
