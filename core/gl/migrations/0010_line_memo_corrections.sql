-- +goose Up
-- Journal entry screen (v0.18): each line may carry its own memo, lines keep
-- the order they were typed in, and an entry that replaces a reversed one
-- points at it (corrects_id). Posted rows are not touched: existing lines
-- keep line_no 0 and an empty memo.
ALTER TABLE gl.journal_lines ADD COLUMN memo TEXT NOT NULL DEFAULT '';
ALTER TABLE gl.journal_lines ADD COLUMN line_no INT NOT NULL DEFAULT 0;
ALTER TABLE gl.journal_entries ADD COLUMN corrects_id UUID REFERENCES gl.journal_entries (id);
-- An entry is corrected at most once (it is reversed at most once).
CREATE UNIQUE INDEX ux_gl_entries_corrects ON gl.journal_entries (company_id, corrects_id)
    WHERE corrects_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS gl.ux_gl_entries_corrects;
ALTER TABLE gl.journal_entries DROP COLUMN IF EXISTS corrects_id;
ALTER TABLE gl.journal_lines DROP COLUMN IF EXISTS line_no;
ALTER TABLE gl.journal_lines DROP COLUMN IF EXISTS memo;
