// Package currency_store implements currency.Store against PostgreSQL.
// Rates are append-only (ADR 2.10): corrections insert a later row, never edit
// an old one. Lookup returns the most recent row with effective_date <= on.
package currency_store

import (
	"context"
	"database/sql"
	"errors"

	currencyapi "citus/core/currency/api"
	"citus/core/currency"
	"citus/core/platform"
)

// Store implements currency.Store.
type Store struct{}

// New constructs the currency store.
func New() *Store { return &Store{} }

var _ currency.Store = (*Store)(nil)

func (s *Store) LookupLatestRate(ctx context.Context, tx platform.Tx, foreign, base string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	var r currencyapi.Rate
	var eff string
	var rateStr string
	err := tx.QueryRowContext(ctx, `
		SELECT foreign_cur, base_cur, rate_type::text, effective_date::text, rate::text, source
		FROM currency.rates
		WHERE company_id = $1 AND foreign_cur = $2 AND base_cur = $3 AND rate_type = $4::currency_rate_type
		  AND effective_date <= $5::date
		ORDER BY effective_date DESC, recorded_at DESC
		LIMIT 1`,
		string(tx.CompanyID()), foreign, base, string(typ), string(on)).Scan(
		&r.Foreign, &r.Base, &r.Type, &eff, &rateStr, &r.Source)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return r, platform.ErrRateMissing
		}
		return r, err
	}
	r.EffectiveDate = platform.Date(eff)
	r.Rate = mustMoney(rateStr)
	return r, nil
}

func (s *Store) RecordRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO currency.rates
		  (company_id, foreign_cur, base_cur, rate_type, effective_date, rate, source, recorded_by)
		VALUES ($1, $2, $3, $4::currency_rate_type, $5::date, $6, $7, $8)`,
		string(tx.CompanyID()), r.Foreign, r.Base, string(r.Type), string(r.EffectiveDate),
		r.Rate.String(), r.Source, nullableUID(tx.UserID()))
	return err
}

// RecordFetchedRate implements currency.Store. The day's current rate is its
// latest row, the one LookupLatestRate would serve.
func (s *Store) RecordFetchedRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) (bool, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO currency.rates
		  (company_id, foreign_cur, base_cur, rate_type, effective_date, rate, source, recorded_by)
		SELECT $1::uuid, $2, $3, $4::currency_rate_type, $5::date, $6::numeric(20,10), $7, $8::uuid
		WHERE NOT EXISTS (
		  SELECT 1 FROM (
		    SELECT rate, source FROM currency.rates
		    WHERE company_id = $1::uuid AND foreign_cur = $2 AND base_cur = $3
		      AND rate_type = $4::currency_rate_type AND effective_date = $5::date
		    ORDER BY recorded_at DESC LIMIT 1) cur
		  WHERE cur.source = 'manual' OR (cur.source = $7 AND cur.rate = $6::numeric(20,10)))`,
		string(tx.CompanyID()), r.Foreign, r.Base, string(r.Type), string(r.EffectiveDate),
		r.Rate.String(), r.Source, nullableUID(tx.UserID()))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// KnownCurrencies returns the codes in currency.currencies.
func (s *Store) KnownCurrencies(ctx context.Context, tx platform.Tx) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM currency.currencies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) MinorPlaces(ctx context.Context, tx platform.Tx, code string) (int32, error) {
	var p int32
	err := tx.QueryRowContext(ctx, `
		SELECT minor_places FROM currency.currencies WHERE id = $1`, code).Scan(&p)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 2, nil
		}
		return 2, err
	}
	return p, nil
}

// BaseCurrency returns the company's base currency (ADR 2.10: fixed once the
// first entry is posted).
func (s *Store) BaseCurrency(ctx context.Context, tx platform.Tx) (string, error) {
	var base string
	err := tx.QueryRowContext(ctx, `
		SELECT base_currency FROM tenancy.companies
		WHERE id = $1`, string(tx.CompanyID())).Scan(&base)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", platform.ErrRateMissing
		}
		return "", err
	}
	return base, nil
}

func mustMoney(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return platform.ZeroMoney()
	}
	return m
}

func nullableUID(u platform.UserID) any {
	if u == "" {
		return nil
	}
	return string(u)
}