-- +goose Up
-- Period-end exchange revaluation (v0.33). A revaluation line changes only
-- the base-currency value of a foreign balance: its original amounts are both
-- zero, so the balance in the foreign currency, the bank register and the
-- reconciliation are untouched. Posted rows are not changed; the constraint
-- only gets wider.
ALTER TABLE gl.journal_lines DROP CONSTRAINT ck_gl_lines_one_side;
ALTER TABLE gl.journal_lines ADD CONSTRAINT ck_gl_lines_one_side CHECK (
    (debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0) OR (debit = 0 AND credit = 0)
);

-- Only the fx module may post such a line, and such a line is all it may post
-- to an AR or AP control account. Mirrors gl_service.Post.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_control_account()
RETURNS TRIGGER AS $$
DECLARE sm TEXT; line RECORD; cm TEXT;
BEGIN
    IF NEW.status <> 'posted' THEN
        RETURN NEW;
    END IF;
    sm := NEW.source_module;
    FOR line IN SELECT account_id, debit, credit FROM gl.journal_lines WHERE entry_id = NEW.id LOOP
        IF line.debit = 0 AND line.credit = 0 THEN
            IF sm <> 'fx' THEN
                RAISE EXCEPTION 'gl: a base-only line can only be posted by an exchange revaluation (entry=%)', NEW.id;
            END IF;
            CONTINUE;
        END IF;
        SELECT control_module INTO cm FROM gl.accounts WHERE id = line.account_id;
        IF cm <> '' AND cm <> 'bank' AND cm <> sm THEN
            RAISE EXCEPTION 'gl: control account owned by % cannot be posted from module %',
                cm, NULLIF(sm, '');
        END IF;
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

-- +goose Down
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
        IF cm <> '' AND cm <> 'bank' AND cm <> sm THEN
            RAISE EXCEPTION 'gl: control account owned by % cannot be posted from module %',
                cm, NULLIF(sm, '');
        END IF;
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd
ALTER TABLE gl.journal_lines DROP CONSTRAINT ck_gl_lines_one_side;
ALTER TABLE gl.journal_lines ADD CONSTRAINT ck_gl_lines_one_side CHECK (
    (debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0)
);
