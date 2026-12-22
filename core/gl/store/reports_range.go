package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Date-range reports (v0.17): the income statement over any ranges and the
// balance sheet / trial balance as of any dates, from posted lines by entry
// date. See glapi.Position and glapi.AccountLedger for the basis.

// reportAccounts returns every account of the company keyed by id, and the
// ids in code order.
func (s *Store) reportAccounts(ctx context.Context, tx platform.Tx) (map[string]glapi.ReportAccount, []string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.type::text, a.report_group,
		       COALESCE(p.code, ''), a.is_active
		FROM gl.accounts a
		LEFT JOIN gl.accounts p ON p.id = a.parent_id
		WHERE a.company_id = $1
		ORDER BY a.code`, string(tx.CompanyID()))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byID := map[string]glapi.ReportAccount{}
	var order []string
	for rows.Next() {
		var id, typ, group string
		var a glapi.ReportAccount
		if err := rows.Scan(&id, &a.Code, &a.Name, &typ, &group, &a.ParentCode, &a.IsActive); err != nil {
			return nil, nil, err
		}
		a.Type, a.Group = glapi.AccountType(typ), glapi.ReportGroup(group)
		byID[id] = a
		order = append(order, id)
	}
	return byID, order, rows.Err()
}

// fiscalYearOf is the fiscal year of the period containing d; past the last
// period, the latest fiscal year started by then; before any, d's calendar
// year.
func fiscalYearOf(ctx context.Context, tx platform.Tx, d platform.Date) (int, error) {
	var y int
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(
		  (SELECT fiscal_year FROM gl.periods
		   WHERE company_id = $1 AND $2::date BETWEEN start_date AND end_date
		   ORDER BY start_date LIMIT 1),
		  (SELECT max(fiscal_year) FROM gl.periods WHERE company_id = $1 AND start_date <= $2::date),
		  extract(year FROM $2::date)::int)`,
		string(tx.CompanyID()), string(d)).Scan(&y)
	return y, err
}

func zeros(n int) []platform.Money {
	out := make([]platform.Money, n)
	for i := range out {
		out[i] = platform.ZeroMoney()
	}
	return out
}

func nullDate(d platform.Date) any {
	if d == "" {
		return nil
	}
	return string(d)
}

// Activity implements glapi.ReportQuery.
func (s *Store) Activity(ctx context.Context, tx platform.Tx, ranges []glapi.DateRange) ([]glapi.AccountAmounts, error) {
	accts, order, err := s.reportAccounts(ctx, tx)
	if err != nil {
		return nil, err
	}
	sums := map[string][]platform.Money{}
	if len(ranges) > 0 {
		minFrom, maxTo := ranges[0].From, ranges[0].To
		for _, r := range ranges[1:] {
			if r.From == "" || (minFrom != "" && r.From < minFrom) {
				minFrom = r.From
			}
			if r.To > maxTo {
				maxTo = r.To
			}
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT l.account_id::text, e.entry_date::text,
			       SUM(l.base_debit - l.base_credit)::text
			FROM gl.journal_lines l
			JOIN gl.journal_entries e ON e.id = l.entry_id
			WHERE l.company_id = $1 AND e.status = 'posted' AND e.entry_type <> 'closing'
			  AND ($2::date IS NULL OR e.entry_date >= $2::date) AND e.entry_date <= $3::date
			GROUP BY l.account_id, e.entry_date`,
			string(tx.CompanyID()), nullDate(minFrom), string(maxTo))
		if err != nil {
			return nil, fmt.Errorf("gl: activity: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, d, amt string
			if err := rows.Scan(&id, &d, &amt); err != nil {
				return nil, err
			}
			m := mustMoney(amt)
			col := sums[id]
			if col == nil {
				col = zeros(len(ranges))
				sums[id] = col
			}
			for i, r := range ranges {
				if (r.From == "" || d >= string(r.From)) && d <= string(r.To) {
					col[i] = col[i].Add(m)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]glapi.AccountAmounts, 0, len(order))
	for _, id := range order {
		col := sums[id]
		if col == nil {
			col = zeros(len(ranges))
		}
		out = append(out, glapi.AccountAmounts{ReportAccount: accts[id], Amounts: col})
	}
	return out, nil
}

// Position implements glapi.ReportQuery.
func (s *Store) Position(ctx context.Context, tx platform.Tx, asOf []platform.Date) (glapi.Position, error) {
	var p glapi.Position
	accts, order, err := s.reportAccounts(ctx, tx)
	if err != nil {
		return p, err
	}
	n := len(asOf)
	p.FiscalYears = make([]int, n)
	p.PriorEarnings = zeros(n)
	sums := map[string][]platform.Money{}
	if n > 0 {
		minD, maxD := asOf[0], asOf[0]
		for i, d := range asOf {
			if d < minD {
				minD = d
			}
			if d > maxD {
				maxD = d
			}
			if p.FiscalYears[i], err = fiscalYearOf(ctx, tx, d); err != nil {
				return p, fmt.Errorf("gl: fiscal year of %s: %w", d, err)
			}
		}
		// Lines up to the earliest date count in every column, so they are
		// summed by fiscal year only (date bucket NULL).
		rows, err := tx.QueryContext(ctx, `
			SELECT l.account_id::text,
			       CASE WHEN e.entry_date <= $2::date THEN '' ELSE e.entry_date::text END,
			       e.fiscal_year, e.entry_type = 'closing',
			       SUM(l.base_debit - l.base_credit)::text
			FROM gl.journal_lines l
			JOIN gl.journal_entries e ON e.id = l.entry_id
			WHERE l.company_id = $1 AND e.status = 'posted' AND e.entry_date <= $3::date
			GROUP BY 1, 2, 3, 4`,
			string(tx.CompanyID()), string(minD), string(maxD))
		if err != nil {
			return p, fmt.Errorf("gl: position: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, d, amt string
			var fy int
			var closing bool
			if err := rows.Scan(&id, &d, &fy, &closing, &amt); err != nil {
				return p, err
			}
			m := mustMoney(amt)
			a := accts[id]
			pl := a.Type == glapi.AccountIncome || a.Type == glapi.AccountExpense
			col := sums[id]
			if col == nil {
				col = zeros(n)
				sums[id] = col
			}
			for i, at := range asOf {
				if d != "" && d > string(at) {
					continue
				}
				y := p.FiscalYears[i]
				switch {
				case closing && fy == y:
					// Moves year y's profit into equity: shown as net income.
				case pl && fy < y:
					p.PriorEarnings[i] = p.PriorEarnings[i].Add(m)
				default:
					col[i] = col[i].Add(m)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return p, err
		}
	}
	p.Accounts = make([]glapi.AccountAmounts, 0, len(order))
	for _, id := range order {
		col := sums[id]
		if col == nil {
			col = zeros(n)
		}
		p.Accounts = append(p.Accounts, glapi.AccountAmounts{ReportAccount: accts[id], Amounts: col})
	}
	return p, nil
}

// AccountLedger implements glapi.ReportQuery.
func (s *Store) AccountLedger(ctx context.Context, tx platform.Tx, code string, r glapi.DateRange) (glapi.AccountLedger, error) {
	l := glapi.AccountLedger{Range: r, Opening: platform.ZeroMoney(),
		Debit: platform.ZeroMoney(), Credit: platform.ZeroMoney()}
	var id, typ, group string
	err := tx.QueryRowContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.type::text, a.report_group,
		       COALESCE(p.code, ''), a.is_active, a.currency
		FROM gl.accounts a
		LEFT JOIN gl.accounts p ON p.id = a.parent_id
		WHERE a.company_id = $1 AND a.code = $2`,
		string(tx.CompanyID()), code).
		Scan(&id, &l.Account.Code, &l.Account.Name, &typ, &group,
			&l.Account.ParentCode, &l.Account.IsActive, &l.Currency)
	if errors.Is(err, sql.ErrNoRows) {
		return l, glapi.ErrAccountNotFound
	}
	if err != nil {
		return l, err
	}
	l.Account.Type, l.Account.Group = glapi.AccountType(typ), glapi.ReportGroup(group)
	pl := l.Account.Type == glapi.AccountIncome || l.Account.Type == glapi.AccountExpense
	fy, err := fiscalYearOf(ctx, tx, r.To)
	if err != nil {
		return l, err
	}
	if !pl && r.From != "" {
		var opening string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(l.base_debit - l.base_credit), 0)::text
			FROM gl.journal_lines l
			JOIN gl.journal_entries e ON e.id = l.entry_id
			WHERE l.company_id = $1 AND l.account_id = $2 AND e.status = 'posted'
			  AND e.entry_date < $3::date
			  AND NOT (e.entry_type = 'closing' AND e.fiscal_year = $4)`,
			string(tx.CompanyID()), id, string(r.From), fy).Scan(&opening); err != nil {
			return l, fmt.Errorf("gl: ledger opening: %w", err)
		}
		l.Opening = mustMoney(opening)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT e.id::text, e.entry_date::text, e.fiscal_year, e.entry_no, e.entry_type::text,
		       COALESCE(NULLIF(l.memo, ''), e.memo), e.source_module, e.source_id, l.currency,
		       l.debit::text, l.credit::text, l.base_debit::text, l.base_credit::text
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id
		WHERE l.company_id = $1 AND l.account_id = $2 AND e.status = 'posted'
		  AND ($3::date IS NULL OR e.entry_date >= $3::date) AND e.entry_date <= $4::date
		  AND NOT (e.entry_type = 'closing' AND ($5 OR e.fiscal_year = $6))
		ORDER BY e.entry_date, e.fiscal_year, e.entry_no, l.line_no, l.id`,
		string(tx.CompanyID()), id, nullDate(r.From), string(r.To), pl, fy)
	if err != nil {
		return l, fmt.Errorf("gl: ledger: %w", err)
	}
	defer rows.Close()
	bal := l.Opening
	for rows.Next() {
		var x glapi.LedgerLine
		var et, d, c, bd, bc string
		if err := rows.Scan(&x.EntryID, &x.EntryDate, &x.FiscalYear, &x.EntryNo, &et,
			&x.Memo, &x.SourceModule, &x.SourceID, &x.Currency, &d, &c, &bd, &bc); err != nil {
			return l, err
		}
		x.EntryType = glapi.EntryType(et)
		x.Debit, x.Credit = mustMoney(d), mustMoney(c)
		x.BaseDebit, x.BaseCredit = mustMoney(bd), mustMoney(bc)
		bal = bal.Add(x.BaseDebit).Sub(x.BaseCredit)
		x.Balance = bal
		l.Debit, l.Credit = l.Debit.Add(x.BaseDebit), l.Credit.Add(x.BaseCredit)
		l.Lines = append(l.Lines, x)
	}
	l.Closing = bal
	return l, rows.Err()
}
