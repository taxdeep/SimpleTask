package gl_store

import (
	"context"
	"database/sql"
	"errors"

	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
)

// Reports are computed from posted journal lines rather than gl.balances:
// gl.balances is summed per period across every entry type, so it cannot
// leave out closing entries, which the income statement and the pre-closing
// trial balance must do. Lines carry everything needed (entry fiscal year
// and type, base amounts) and are indexed by (company, account, entry).

// sides is a debit/credit pair.
type sides struct{ d, c platform.Money }

func (s sides) add(o sides) sides { return sides{s.d.Add(o.d), s.c.Add(o.c)} }
func (s sides) net() platform.Money { return s.d.Sub(s.c) }

// accountYear is one account's base-currency sums relative to fiscal year Y.
type accountYear struct {
	code, name string
	typ        glapi.AccountType
	prior      sides // every posted entry of fiscal years before Y
	year       sides // Y's posted entries, closing entries excluded
	closing    sides // Y's closing entries (month-end / year-end close)
}

func (a accountYear) isPL() bool {
	return a.typ == glapi.AccountIncome || a.typ == glapi.AccountExpense
}

// yearSums returns every account of the company (including ones with no
// activity, so callers such as account pickers see the whole chart) with
// its sums relative to fiscalYear. Entries of later years are ignored.
func (s *Store) yearSums(ctx context.Context, tx platform.Tx, fiscalYear int) ([]accountYear, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.code, a.name, a.type::text,
		       COALESCE(SUM(l.base_debit)  FILTER (WHERE e.fiscal_year <  $2), 0)::text,
		       COALESCE(SUM(l.base_credit) FILTER (WHERE e.fiscal_year <  $2), 0)::text,
		       COALESCE(SUM(l.base_debit)  FILTER (WHERE e.fiscal_year =  $2 AND e.entry_type <> 'closing'), 0)::text,
		       COALESCE(SUM(l.base_credit) FILTER (WHERE e.fiscal_year =  $2 AND e.entry_type <> 'closing'), 0)::text,
		       COALESCE(SUM(l.base_debit)  FILTER (WHERE e.fiscal_year =  $2 AND e.entry_type =  'closing'), 0)::text,
		       COALESCE(SUM(l.base_credit) FILTER (WHERE e.fiscal_year =  $2 AND e.entry_type =  'closing'), 0)::text
		FROM gl.accounts a
		LEFT JOIN gl.journal_lines l
		       ON l.company_id = a.company_id AND l.account_id = a.id
		LEFT JOIN gl.journal_entries e
		       ON e.id = l.entry_id AND e.status = 'posted' AND e.fiscal_year <= $2
		WHERE a.company_id = $1
		GROUP BY a.id, a.code, a.name, a.type
		ORDER BY a.code`,
		string(tx.CompanyID()), fiscalYear)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []accountYear
	for rows.Next() {
		var a accountYear
		var typ string
		var pd, pc, yd, yc, cd, cc string
		if err := rows.Scan(&a.code, &a.name, &typ, &pd, &pc, &yd, &yc, &cd, &cc); err != nil {
			return nil, err
		}
		a.typ = glapi.AccountType(typ)
		a.prior = sides{mustMoney(pd), mustMoney(pc)}
		a.year = sides{mustMoney(yd), mustMoney(yc)}
		a.closing = sides{mustMoney(cd), mustMoney(cc)}
		out = append(out, a)
	}
	return out, rows.Err()
}

func row(a accountYear, s sides) glapi.BalanceRow {
	return glapi.BalanceRow{AccountCode: a.code, AccountName: a.name, AccountType: a.typ, Debit: s.d, Credit: s.c}
}

// computedEquity is a derived equity row holding `net` (debit - credit) on
// its natural side.
func computedEquity(kind, name string, net platform.Money) glapi.BalanceRow {
	r := glapi.BalanceRow{AccountName: name, AccountType: glapi.AccountEquity, Computed: kind,
		Debit: platform.ZeroMoney(), Credit: platform.ZeroMoney()}
	if net.Cmp(platform.ZeroMoney()) > 0 {
		r.Debit = net
	} else {
		r.Credit = platform.ZeroMoney().Sub(net)
	}
	return r
}

// TrialBalance implements glapi.ReportQuery (pre-closing trial balance).
func (s *Store) TrialBalance(ctx context.Context, tx platform.Tx, fiscalYear int) ([]glapi.BalanceRow, error) {
	accts, err := s.yearSums(ctx, tx, fiscalYear)
	if err != nil {
		return nil, err
	}
	out := make([]glapi.BalanceRow, 0, len(accts)+1)
	priorPL := platform.ZeroMoney()
	for _, a := range accts {
		if a.isPL() {
			// Only this year's P&L; earlier years' is carried below.
			out = append(out, row(a, a.year))
			priorPL = priorPL.Add(a.prior.net())
		} else {
			out = append(out, row(a, a.prior.add(a.year)))
		}
	}
	if !priorPL.IsZero() {
		out = append(out, computedEquity(glapi.ComputedPriorUnclosedEarnings, "Prior years' unclosed earnings", priorPL))
	}
	return out, nil
}

// BalanceSheet implements glapi.ReportQuery.
func (s *Store) BalanceSheet(ctx context.Context, tx platform.Tx, fiscalYear int) ([]glapi.BalanceRow, error) {
	accts, err := s.yearSums(ctx, tx, fiscalYear)
	if err != nil {
		return nil, err
	}
	var out []glapi.BalanceRow
	unclosed := platform.ZeroMoney()
	for _, a := range accts {
		all := a.prior.add(a.year).add(a.closing)
		if a.isPL() {
			unclosed = unclosed.Add(all.net())
			continue
		}
		out = append(out, row(a, all))
	}
	if !unclosed.IsZero() {
		out = append(out, computedEquity(glapi.ComputedUnclosedEarnings, "Unclosed earnings", unclosed))
	}
	return out, nil
}

// IncomeStatement implements glapi.ReportQuery.
func (s *Store) IncomeStatement(ctx context.Context, tx platform.Tx, fiscalYear int) ([]glapi.BalanceRow, error) {
	accts, err := s.yearSums(ctx, tx, fiscalYear)
	if err != nil {
		return nil, err
	}
	var out []glapi.BalanceRow
	for _, a := range accts {
		if a.isPL() {
			out = append(out, row(a, a.year))
		}
	}
	return out, nil
}

// AccountPeriods implements glapi.ReportQuery.
func (s *Store) AccountPeriods(ctx context.Context, tx platform.Tx, accountCode string) (glapi.AccountDetail, error) {
	var d glapi.AccountDetail
	var id, typ string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, code, name, type::text FROM gl.accounts
		WHERE company_id = $1 AND code = $2`,
		string(tx.CompanyID()), accountCode).Scan(&id, &d.AccountCode, &d.AccountName, &typ)
	if errors.Is(err, sql.ErrNoRows) {
		return d, glapi.ErrAccountNotFound
	}
	if err != nil {
		return d, err
	}
	d.AccountType = glapi.AccountType(typ)

	rows, err := tx.QueryContext(ctx, `
		SELECT p.fiscal_year, p.period_no, p.start_date::text, p.end_date::text,
		       COALESCE(SUM(l.base_debit)  FILTER (WHERE e.entry_type <> 'closing'), 0)::text,
		       COALESCE(SUM(l.base_credit) FILTER (WHERE e.entry_type <> 'closing'), 0)::text,
		       COALESCE(SUM(l.base_debit)  FILTER (WHERE e.entry_type =  'closing'), 0)::text,
		       COALESCE(SUM(l.base_credit) FILTER (WHERE e.entry_type =  'closing'), 0)::text
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		JOIN gl.periods p ON p.id = e.period_id
		WHERE l.company_id = $1 AND l.account_id = $2
		GROUP BY p.id, p.fiscal_year, p.period_no, p.start_date, p.end_date
		ORDER BY p.start_date`,
		string(tx.CompanyID()), id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	balance := platform.ZeroMoney()
	for rows.Next() {
		var r glapi.AccountPeriodRow
		var dr, cr, cd, cc string
		if err := rows.Scan(&r.FiscalYear, &r.PeriodNo, &r.StartDate, &r.EndDate, &dr, &cr, &cd, &cc); err != nil {
			return d, err
		}
		r.Debit, r.Credit = mustMoney(dr), mustMoney(cr)
		r.ClosingDebit, r.ClosingCredit = mustMoney(cd), mustMoney(cc)
		balance = balance.Add(r.Debit).Sub(r.Credit).Add(r.ClosingDebit).Sub(r.ClosingCredit)
		r.Balance = balance
		d.Periods = append(d.Periods, r)
	}
	return d, rows.Err()
}

// CurrentFiscalYear implements glapi.ReportQuery. It falls back to the
// calendar year when no period contains today.
func (s *Store) CurrentFiscalYear(ctx context.Context, tx platform.Tx) (int, error) {
	var y int
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(
		  (SELECT fiscal_year FROM gl.periods
		   WHERE company_id = $1 AND CURRENT_DATE BETWEEN start_date AND end_date
		   ORDER BY start_date LIMIT 1),
		  extract(year FROM CURRENT_DATE)::int)`,
		string(tx.CompanyID())).Scan(&y)
	return y, err
}
