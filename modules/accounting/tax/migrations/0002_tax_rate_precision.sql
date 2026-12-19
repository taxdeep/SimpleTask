-- +goose Up
-- QST is 9.975%, which needs 5 decimal places. NUMERIC(10,4) truncated it to
-- 0.0998 (9.98%), a 0.005% systematic error on every Quebec invoice. Widen the
-- rate and recoverable_pct columns to 6 decimal places (10^-6 precision).
ALTER TABLE tax.codes
    ALTER COLUMN rate TYPE NUMERIC(12,6),
    ALTER COLUMN recoverable_pct TYPE NUMERIC(12,6);

-- Repair any value truncated by the old precision.
UPDATE tax.codes SET rate = 0.09975 WHERE code = 'QST9975' AND rate = 0.0998;

-- +goose Down
ALTER TABLE tax.codes
    ALTER COLUMN rate TYPE NUMERIC(10,4),
    ALTER COLUMN recoverable_pct TYPE NUMERIC(10,4);