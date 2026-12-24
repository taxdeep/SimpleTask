package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	currencyapi "citus/core/currency/api"
	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// maxRate is above any real exchange rate and fits gl.journal_lines.fx_rate.
const maxRate = 1_000_000_000

// ParseRate reads the optional exchange rate of a document request: "" is
// zero, meaning the day's own rate; anything but a number above zero is
// refused rather than silently replaced.
func ParseRate(s string) (platform.Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return platform.ZeroMoney(), nil
	}
	m, ok := platform.NewMoneyFromString(s)
	if m = m.RoundToMinorUnits(10); !ok || m.Cmp(platform.ZeroMoney()) <= 0 || m.Cmp(platform.NewMoneyFromInt(maxRate)) >= 0 {
		return platform.ZeroMoney(), gl_domain.Refuse("gl.bad_rate", "exchange rate %q must be a number greater than 0", s)
	}
	return m, nil
}

// DocRate is the exchange rate a document posts at: 1 in the base currency,
// the rate the user gave, or else the previous day's closing rate, fetched
// when it is not stored yet. A foreign document without any rate is refused.
func DocRate(ctx context.Context, tx platform.Tx, rates currencyapi.Rates, currency string, on platform.Date,
	given platform.Money) (platform.Money, error) {
	if !given.IsZero() {
		base, err := glapi.BaseCurrency(ctx, tx)
		if err != nil {
			return platform.ZeroMoney(), err
		}
		if currency != "" && currency != base {
			return given, nil
		}
		return platform.NewMoneyFromInt(1), nil
	}
	if currency == "" {
		return platform.NewMoneyFromInt(1), nil
	}
	_, rate, err := rates.ConvertToBase(ctx, tx, currency, platform.NewMoneyFromInt(1), on)
	if err != nil {
		return platform.ZeroMoney(), fmt.Errorf("exchange rate for %s on %s: %w", currency, on, err)
	}
	return rate, nil
}

// PostedRate is the rate a document in currency was posted at, "" when it has
// no entry. It is read from the ledger, the only place it is kept.
func PostedRate(ctx context.Context, tx platform.Tx, entryID, currency string) (string, error) {
	if entryID == "" {
		return "", nil
	}
	var rate string
	err := tx.QueryRowContext(ctx, `
		SELECT trim_scale(fx_rate)::text FROM gl.journal_lines
		WHERE entry_id = $1::uuid AND currency = $2 LIMIT 1`, entryID, currency).Scan(&rate)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("bizdoc: posted rate: %w", err)
	}
	return rate, nil
}
