-- +goose Up
-- Business line party fields (docs/ui-design/business-lines/BL-00 §8,
-- BL-01 §2.8). All optional; NULL terms / limit mean "use the line default"
-- and "no limit".
ALTER TABLE parties.parties
    ADD COLUMN contact_name       TEXT NOT NULL DEFAULT '',
    ADD COLUMN payment_terms_days INT,
    ADD COLUMN credit_limit       NUMERIC(19,4),
    ADD COLUMN shipping_address   TEXT NOT NULL DEFAULT '',
    ADD COLUMN default_account    TEXT NOT NULL DEFAULT '',
    ADD COLUMN default_tax_code   TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT ck_parties_terms CHECK (payment_terms_days BETWEEN 0 AND 365),
    ADD CONSTRAINT ck_parties_credit_limit CHECK (credit_limit >= 0);

-- +goose Down
ALTER TABLE parties.parties
    DROP CONSTRAINT ck_parties_credit_limit,
    DROP CONSTRAINT ck_parties_terms,
    DROP COLUMN default_tax_code,
    DROP COLUMN default_account,
    DROP COLUMN shipping_address,
    DROP COLUMN credit_limit,
    DROP COLUMN payment_terms_days,
    DROP COLUMN contact_name;
