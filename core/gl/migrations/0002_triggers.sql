-- +goose Up
-- Database-enforced accounting invariants (ADR 2.x). These run even when
-- application code is bypassed; they are the "must always be right" layer.

-- ── 1. Posted entries and their lines are immutable ─────────────────────────
-- Reversal is NOT a modification: it inserts a new entry whose reverses_id
-- points at the original (ADR D7). This rule therefore has no exception.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_entries_immutable()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'gl: posted journal entry is immutable (id=%)', OLD.id;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_lines_immutable()
RETURNS TRIGGER AS $$
DECLARE st gl_entry_status;
BEGIN
    SELECT status INTO st FROM gl.journal_entries WHERE id = COALESCE(NEW.entry_id, OLD.entry_id);
    IF st = 'posted' THEN
        RAISE EXCEPTION 'gl: lines of a posted entry are immutable (entry=%)', COALESCE(NEW.entry_id, OLD.entry_id);
    END IF;
    -- A BEFORE trigger returning NULL cancels the row operation. Only the
    -- posted case should cancel (via RAISE); otherwise let the row through.
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_gl_entries_immutable ON gl.journal_entries;
CREATE TRIGGER trg_gl_entries_immutable
    BEFORE UPDATE OR DELETE ON gl.journal_entries
    FOR EACH ROW
    WHEN (OLD.status = 'posted')
    EXECUTE FUNCTION gl.fn_entries_immutable();

DROP TRIGGER IF EXISTS trg_gl_lines_immutable ON gl.journal_lines;
CREATE TRIGGER trg_gl_lines_immutable
    BEFORE INSERT OR UPDATE OR DELETE ON gl.journal_lines
    FOR EACH ROW
    EXECUTE FUNCTION gl.fn_lines_immutable();

-- ── 2. Balance check at posting time ────────────────────────────────────────
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_balance_on_post()
RETURNS TRIGGER AS $$
DECLARE d NUMERIC; c NUMERIC; n INT;
BEGIN
    IF OLD.status <> 'posted' AND NEW.status = 'posted' THEN
        SELECT COALESCE(SUM(base_debit),0), COALESCE(SUM(base_credit),0), COUNT(*)
          INTO d, c, n
          FROM gl.journal_lines WHERE entry_id = NEW.id;
        IF d <> c THEN
            RAISE EXCEPTION 'gl: unbalanced entry (debit=% credit=%, entry=%)', d, c, NEW.id;
        END IF;
        IF n < 2 THEN
            RAISE EXCEPTION 'gl: entry must have at least two lines (entry=%)', NEW.id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_gl_entries_balance ON gl.journal_entries;
CREATE TRIGGER trg_gl_entries_balance
    BEFORE UPDATE OF status ON gl.journal_entries
    FOR EACH ROW
    EXECUTE FUNCTION gl.fn_check_balance_on_post();

-- ── 3. Postable leaf account check ──────────────────────────────────────────
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_postable_account()
RETURNS TRIGGER AS $$
DECLARE ok BOOLEAN;
BEGIN
    SELECT a.is_postable INTO ok FROM gl.accounts a WHERE a.id = NEW.account_id;
    IF ok IS DISTINCT FROM TRUE THEN
        RAISE EXCEPTION 'gl: account is not postable (account=%)', NEW.account_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_gl_lines_postable ON gl.journal_lines;
CREATE TRIGGER trg_gl_lines_postable
    BEFORE INSERT OR UPDATE OF account_id ON gl.journal_lines
    FOR EACH ROW
    EXECUTE FUNCTION gl.fn_check_postable_account();

-- ── 4. Period status at posting time ────────────────────────────────────────
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_period_open()
RETURNS TRIGGER AS $$
DECLARE st gl_period_status; et gl_entry_type;
BEGIN
    SELECT status INTO st FROM gl.periods WHERE id = NEW.period_id;
    SELECT entry_type INTO et FROM gl.journal_entries WHERE id = NEW.id;
    IF st = 'closed' THEN
        RAISE EXCEPTION 'gl: period is closed (period=%)', NEW.period_id;
    END IF;
    IF st = 'locked' AND et <> 'adjusting' THEN
        RAISE EXCEPTION 'gl: period is locked; only adjusting entries allowed (period=%)', NEW.period_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_gl_entries_period ON gl.journal_entries;
CREATE TRIGGER trg_gl_entries_period
    BEFORE INSERT OR UPDATE OF period_id, status ON gl.journal_entries
    FOR EACH ROW
    WHEN (NEW.status = 'posted')
    EXECUTE FUNCTION gl.fn_check_period_open();

-- ── 5. Control account write restriction ────────────────────────────────────
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_control_account()
RETURNS TRIGGER AS $$
DECLARE sm TEXT; line RECORD; cm TEXT;
BEGIN
    IF NEW.status <> 'posted' THEN
        RETURN NEW;
    END IF;
    sm := NEW.source_module;
    FOR line IN SELECT account_id FROM gl.journal_lines WHERE entry_id = NEW.id LOOP
        SELECT control_module INTO cm FROM gl.accounts WHERE id = line.account_id;
        IF cm <> '' AND cm <> sm THEN
            RAISE EXCEPTION 'gl: control account owned by % cannot be posted from module %',
                cm, NULLIF(sm, '');
        END IF;
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_gl_entries_control ON gl.journal_entries;
CREATE TRIGGER trg_gl_entries_control
    BEFORE UPDATE OF status ON gl.journal_entries
    FOR EACH ROW
    WHEN (NEW.status = 'posted')
    EXECUTE FUNCTION gl.fn_check_control_account();