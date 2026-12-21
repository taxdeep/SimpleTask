-- +goose Up
-- Currency rule at posting (mirrors glapi.CheckLineCurrency): a foreign
-- currency account (currency <> the company's base) takes lines in its own
-- currency only; an account in the base currency takes lines in any currency,
-- since the ledger keeps it in base amounts. The postable check is unchanged.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gl.fn_check_postable_account()
RETURNS TRIGGER AS $$
DECLARE ok BOOLEAN; acur TEXT; base TEXT;
BEGIN
    SELECT a.is_postable, a.currency INTO ok, acur FROM gl.accounts a WHERE a.id = NEW.account_id;
    IF ok IS DISTINCT FROM TRUE THEN
        RAISE EXCEPTION 'gl: account is not postable (account=%)', NEW.account_id;
    END IF;
    SELECT NULLIF(c.base_currency, '') INTO base FROM tenancy.companies c WHERE c.id = NEW.company_id;
    base := COALESCE(base, 'CAD');
    IF acur <> base AND NEW.currency <> acur THEN
        RAISE EXCEPTION 'gl: account in % takes % lines only (line currency %)', acur, acur, NEW.currency;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;
-- +goose StatementEnd

-- A foreign currency account created before enabled currencies were checked
-- (v0.11) may be in a currency the company has not enabled; enable it, so the
-- account stays usable (journal header, bank page). gl.accounts is under
-- forced row-level security, so each company is read with its own
-- app.company_id (transaction-local).
-- +goose StatementBegin
DO $$
DECLARE c RECORD; extra TEXT;
BEGIN
    IF to_regclass('tenancy.companies') IS NULL THEN
        RETURN;
    END IF;
    FOR c IN SELECT id, base_currency, allowed_currencies FROM tenancy.companies LOOP
        PERFORM set_config('app.company_id', c.id::text, true);
        SELECT string_agg(DISTINCT a.currency, ',') INTO extra
        FROM gl.accounts a
        WHERE a.company_id = c.id AND a.currency <> c.base_currency
          AND NOT (a.currency = ANY (string_to_array(c.allowed_currencies, ',')));
        IF extra IS NOT NULL THEN
            UPDATE tenancy.companies t
            SET allowed_currencies = (
                SELECT string_agg(cur, ',' ORDER BY cur) FROM (
                    SELECT trim(x) AS cur FROM unnest(string_to_array(c.allowed_currencies || ',' || extra, ',')) x
                    WHERE trim(x) <> ''
                    GROUP BY trim(x)
                ) s)
            WHERE t.id = c.id;
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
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
