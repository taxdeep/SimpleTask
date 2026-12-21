-- +goose Up
-- Every currency the ECB reference rates quote (plus EUR), so a company may
-- enable any of them and fetched rates can be recorded (currency.rates has a
-- foreign key to this list). minor_places follows ISO 4217.
INSERT INTO currency.currencies (id, name, minor_places) VALUES
    ('AUD', 'Australian Dollar', 2),
    ('BGN', 'Bulgarian Lev', 2),
    ('BRL', 'Brazilian Real', 2),
    ('CHF', 'Swiss Franc', 2),
    ('CNY', 'Chinese Yuan', 2),
    ('CZK', 'Czech Koruna', 2),
    ('DKK', 'Danish Krone', 2),
    ('HKD', 'Hong Kong Dollar', 2),
    ('HUF', 'Hungarian Forint', 2),
    ('IDR', 'Indonesian Rupiah', 2),
    ('ILS', 'Israeli New Shekel', 2),
    ('INR', 'Indian Rupee', 2),
    ('ISK', 'Icelandic Krona', 0),
    ('KRW', 'South Korean Won', 0),
    ('MXN', 'Mexican Peso', 2),
    ('MYR', 'Malaysian Ringgit', 2),
    ('NOK', 'Norwegian Krone', 2),
    ('NZD', 'New Zealand Dollar', 2),
    ('PHP', 'Philippine Peso', 2),
    ('PLN', 'Polish Zloty', 2),
    ('RON', 'Romanian Leu', 2),
    ('SEK', 'Swedish Krona', 2),
    ('SGD', 'Singapore Dollar', 2),
    ('THB', 'Thai Baht', 2),
    ('TRY', 'Turkish Lira', 2),
    ('ZAR', 'South African Rand', 2)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
-- Rates may already reference these currencies; the list is left in place.
SELECT 1;
