-- +goose Up
-- Bank accounts (control_module 'bank') are owned by the bank module but open
-- to postings from any source, like QuickBooks / Sage: a manual entry may
-- record a shareholder loan deposited or a transfer between accounts. AR and
-- AP control accounts stay restricted to their module. Mirrors
-- glapi.RestrictsPosting.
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
        IF cm <> '' AND cm <> sm THEN
            RAISE EXCEPTION 'gl: control account owned by % cannot be posted from module %',
                cm, NULLIF(sm, '');
        END IF;
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd
