-- +goose Up
-- Period rule at posting time (ADR 2.2), aligned with the poster service:
-- a locked period (month-end done) takes adjusting entries and the closing
-- entry of the year-end close, which posts into the year's last period even
-- when its month-end close has locked it; a closed period takes nothing.
--
-- The entry type is read from NEW: the old version read it from the table,
-- which on INSERT ... status='posted' does not have the row yet.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_period_open()
RETURNS TRIGGER AS $$
DECLARE st gl_period_status;
BEGIN
    SELECT status INTO st FROM gl.periods WHERE id = NEW.period_id;
    IF st = 'closed' THEN
        RAISE EXCEPTION 'gl: period is closed (period=%)', NEW.period_id;
    END IF;
    IF st = 'locked' AND NEW.entry_type NOT IN ('adjusting', 'closing') THEN
        RAISE EXCEPTION 'gl: period is locked; only adjusting entries allowed (period=%)', NEW.period_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

-- +goose Down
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
