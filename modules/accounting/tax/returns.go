// Sales tax returns: GST/HST (GST34, CRA), QST (Revenu Québec) and the
// provincial PST/RST returns, computed from the ledger.
//
// A return covers the tax journal lines of its components: the lines tagged
// with one of the form's tax codes that sit on a balance-sheet account (the
// payable a sale credits, the receivable a purchase debits; the
// non-recoverable PST on a purchase sits on the expense account and is not
// part of any return). Output tax is the credit balance of the liability
// lines, input tax (ITC/ITR) the debit balance of the asset lines.
//
// Each line is reported once (tax.return_lines): a return takes every
// unreported line dated up to its period end, so an entry dated in a period
// already filed (a late bill, a void) is picked up by the next return, as
// QuickBooks reports "prior period adjustments". Paying (or receiving the
// refund of) a return posts one entry that clears those amounts out of the
// tax accounts against the bank.
package tax

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Forms.
const (
	FormGST34 = "GST34" // GST/HST, CRA
	FormQST   = "QST"   // Revenu Québec
	FormPST   = "PST"   // a province's PST / RST (Jurisdiction: BC, SK, MB)
)

// ReturnSpec names a return: form, province (PST only) and period.
type ReturnSpec struct {
	Form         string `json:"form"`
	Jurisdiction string `json:"jurisdiction"`
	From         string `json:"period_start"`
	To           string `json:"period_end"`
	// Expected is what the user saw in the preview; filing is refused when the
	// books have changed since. Omitted does not check.
	Expected *ReturnFigures `json:"expected,omitempty"`
}

// ReturnFigures are the figures of a return a user has looked at.
type ReturnFigures struct {
	Sales     platform.Money `json:"sales"`
	OutputTax platform.Money `json:"output_tax"`
	InputTax  platform.Money `json:"input_tax"`
	Lines     int            `json:"lines"`
}

// ReturnLine is one tax journal line of a return.
type ReturnLine struct {
	LineID      string         `json:"line_id"`
	EntryID     string         `json:"entry_id"`
	EntryNo     int            `json:"entry_no"`
	FiscalYear  int            `json:"fiscal_year"`
	EntryDate   string         `json:"entry_date"`
	Memo        string         `json:"memo"`
	Source      string         `json:"source"`
	TaxCode     string         `json:"tax_code"`
	AccountCode string         `json:"account_code"`
	Output      platform.Money `json:"output"` // tax collected (+) / given back on a credit note (-)
	Input       platform.Money `json:"input"`  // tax recoverable (+) / reversed (-)
	Prior       bool           `json:"prior"`  // dated before the period
}

// ReturnCode is the return's total for one tax code.
type ReturnCode struct {
	Code   string         `json:"code"`
	Name   string         `json:"name"`
	Output platform.Money `json:"output"`
	Input  platform.Money `json:"input"`
}

// Return is a computed (preview) or filed return. For GST34 Sales is line
// 101, OutputTax 103, InputTax 106 and NetTax 109 (positive: to pay,
// negative: refund). For PST Sales is the sales the tax applies to.
type Return struct {
	ID             string         `json:"id,omitempty"`
	Form           string         `json:"form"`
	Jurisdiction   string         `json:"jurisdiction"`
	PeriodStart    string         `json:"period_start"`
	PeriodEnd      string         `json:"period_end"`
	Status         string         `json:"status"` // preview | filed | paid
	Sales          platform.Money `json:"sales"`
	OutputTax      platform.Money `json:"output_tax"`
	InputTax       platform.Money `json:"input_tax"`
	NetTax         platform.Money `json:"net_tax"`
	PriorLines     int            `json:"prior_lines"`
	FiledAt        string         `json:"filed_at,omitempty"`
	PaymentDate    string         `json:"payment_date,omitempty"`
	PaymentAccount string         `json:"payment_account,omitempty"`
	PaymentEntryID string         `json:"payment_entry_id,omitempty"`
	Codes          []ReturnCode   `json:"codes"`
	Lines          []ReturnLine   `json:"lines,omitempty"`
}

// Service files and pays returns.
type Service struct {
	eng engineapi.Engine
}

// NewService constructs the returns service.
func NewService(eng engineapi.Engine) *Service { return &Service{eng: eng} }

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (sp *ReturnSpec) check() error {
	sp.Form = strings.ToUpper(strings.TrimSpace(sp.Form))
	sp.Jurisdiction = strings.ToUpper(strings.TrimSpace(sp.Jurisdiction))
	switch sp.Form {
	case FormGST34:
		sp.Jurisdiction = "CRA"
	case FormQST:
		sp.Jurisdiction = "QC"
	case FormPST:
		if sp.Jurisdiction == "" || sp.Jurisdiction == "CRA" || sp.Jurisdiction == "QC" {
			return Refuse("tax.bad_jurisdiction", "tax: a PST return needs its province (BC, SK, MB…)")
		}
	default:
		return Refuse("tax.bad_form", "tax: form must be GST34, QST or PST")
	}
	if !dateRe.MatchString(sp.From) || !dateRe.MatchString(sp.To) || sp.To < sp.From {
		return Refuse("tax.bad_period", "tax: the period needs a start and an end date (YYYY-MM-DD), start first")
	}
	return nil
}

// formCodes returns the single codes the form reports, and the codes
// (singles and groups holding them) whose sales count as the form's sales.
func formCodes(ctx context.Context, tx platform.Tx, sp ReturnSpec) (codes map[string]string, salesCodes []string, err error) {
	co := string(tx.CompanyID())
	var where string
	switch sp.Form {
	case FormGST34:
		where = `tax_type IN ('GST','HST')`
	case FormQST:
		where = `tax_type = 'QST'`
	default:
		where = `tax_type IN ('PST','RST') AND jurisdiction = $2`
	}
	args := []any{co}
	if sp.Form == FormPST {
		args = append(args, sp.Jurisdiction)
	}
	rows, err := tx.QueryContext(ctx, `SELECT code, name FROM tax.codes WHERE company_id = $1 AND NOT is_group AND `+where, args...)
	if err != nil {
		return nil, nil, err
	}
	codes = map[string]string{}
	var list []string
	for rows.Next() {
		var c, n string
		if err := rows.Scan(&c, &n); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		codes[c] = n
		list = append(list, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	salesCodes = append(salesCodes, list...)
	if len(list) > 0 {
		grows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT group_code FROM tax.code_parts
			WHERE company_id = $1 AND part_code = ANY(string_to_array($2, ','))`, co, strings.Join(list, ","))
		if err != nil {
			return nil, nil, err
		}
		for grows.Next() {
			var g string
			if err := grows.Scan(&g); err != nil {
				_ = grows.Close()
				return nil, nil, err
			}
			salesCodes = append(salesCodes, g)
		}
		_ = grows.Close()
		if err := grows.Err(); err != nil {
			return nil, nil, err
		}
	}
	return codes, salesCodes, nil
}

// Preview computes a return from the ledger without filing it.
func (s *Service) Preview(ctx context.Context, tx platform.Tx, sp ReturnSpec) (Return, error) {
	if err := sp.check(); err != nil {
		return Return{}, err
	}
	r := Return{Form: sp.Form, Jurisdiction: sp.Jurisdiction, PeriodStart: sp.From, PeriodEnd: sp.To,
		Status: "preview", Codes: []ReturnCode{}, Lines: []ReturnLine{}}
	codes, salesCodes, err := formCodes(ctx, tx, sp)
	if err != nil {
		return Return{}, err
	}
	co := string(tx.CompanyID())

	// Sales: for GST34 / QST every revenue of the period (line 101 takes all
	// supplies, zero-rated and exempt included); for PST the sales carrying
	// the province's tax.
	salesSQL := `
		SELECT COALESCE(SUM(l.base_credit - l.base_debit), 0)::text
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND e.status = 'posted' AND e.entry_type <> 'closing'
		  AND a.type = 'income' AND e.entry_date BETWEEN $2::date AND $3::date`
	salesArgs := []any{co, sp.From, sp.To}
	if sp.Form == FormPST {
		salesSQL += ` AND l.tax_code = ANY(string_to_array($4, ','))`
		salesArgs = append(salesArgs, strings.Join(salesCodes, ","))
	}
	var sales string
	if err := tx.QueryRowContext(ctx, salesSQL, salesArgs...).Scan(&sales); err != nil {
		return Return{}, fmt.Errorf("tax: return sales: %w", err)
	}
	r.Sales = money(sales)

	if len(codes) == 0 {
		return r, nil
	}
	list := make([]string, 0, len(codes))
	for c := range codes {
		list = append(list, c)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id::text, e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text, e.memo, e.source_module,
		       l.tax_code, a.code, a.type::text, l.base_debit::text, l.base_credit::text
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND e.status = 'posted' AND e.entry_type <> 'closing'
		  AND l.tax_code = ANY(string_to_array($2, ','))
		  AND a.type IN ('asset', 'liability')
		  AND e.entry_date <= $3::date
		  AND NOT EXISTS (SELECT 1 FROM tax.return_lines rl
		                  WHERE rl.company_id = l.company_id AND rl.line_id = l.id)
		ORDER BY e.entry_date, e.fiscal_year, e.entry_no`, co, strings.Join(list, ","), sp.To)
	if err != nil {
		return Return{}, fmt.Errorf("tax: return lines: %w", err)
	}
	defer rows.Close()
	byCode := map[string]*ReturnCode{}
	var order []string
	for rows.Next() {
		var l ReturnLine
		var typ, debit, credit string
		if err := rows.Scan(&l.LineID, &l.EntryID, &l.EntryNo, &l.FiscalYear, &l.EntryDate, &l.Memo, &l.Source,
			&l.TaxCode, &l.AccountCode, &typ, &debit, &credit); err != nil {
			return Return{}, err
		}
		d, c := money(debit), money(credit)
		if typ == "liability" {
			l.Output = c.Sub(d)
		} else {
			l.Input = d.Sub(c)
		}
		l.Prior = l.EntryDate < sp.From
		if l.Prior {
			r.PriorLines++
		}
		r.OutputTax = r.OutputTax.Add(l.Output)
		r.InputTax = r.InputTax.Add(l.Input)
		rc, ok := byCode[l.TaxCode]
		if !ok {
			rc = &ReturnCode{Code: l.TaxCode, Name: codes[l.TaxCode]}
			byCode[l.TaxCode] = rc
			order = append(order, l.TaxCode)
		}
		rc.Output = rc.Output.Add(l.Output)
		rc.Input = rc.Input.Add(l.Input)
		r.Lines = append(r.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return Return{}, err
	}
	for _, c := range order {
		r.Codes = append(r.Codes, *byCode[c])
	}
	r.NetTax = r.OutputTax.Sub(r.InputTax)
	return r, nil
}

// File files a return: it records the figures and marks its lines as
// reported. Returns of one form and province follow each other: the period
// must start after the last filed one ends.
func (s *Service) File(ctx context.Context, tx platform.Tx, sp ReturnSpec) (Return, error) {
	if err := sp.check(); err != nil {
		return Return{}, err
	}
	co := string(tx.CompanyID())
	// Serialise filings of the company (and lock out a concurrent one).
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('tax.returns:' || $1))`, co); err != nil {
		return Return{}, err
	}
	var lastEnd string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(period_end)::text, '') FROM tax.returns
		WHERE company_id = $1 AND form = $2 AND jurisdiction = $3`, co, sp.Form, sp.Jurisdiction).Scan(&lastEnd); err != nil {
		return Return{}, err
	}
	if lastEnd != "" && sp.From <= lastEnd {
		return Return{}, Refuse("tax.return_overlap", "tax: a %s return is already filed up to %s; the next one starts after it", sp.Form, lastEnd)
	}
	r, err := s.Preview(ctx, tx, sp)
	if err != nil {
		return Return{}, err
	}
	if x := sp.Expected; x != nil && (!x.Sales.Equal(r.Sales) || !x.OutputTax.Equal(r.OutputTax) ||
		!x.InputTax.Equal(r.InputTax) || x.Lines != len(r.Lines)) {
		return Return{}, Refuse("tax.changed", "tax: the books have changed since the preview; the net tax is now %s", r.NetTax)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO tax.returns (company_id, form, jurisdiction, period_start, period_end, status,
		                         sales, output_tax, input_tax, net_tax, prior_lines, filed_by)
		VALUES ($1, $2, $3, $4::date, $5::date, 'filed', $6, $7, $8, $9, $10, NULLIF($11, '')::uuid)
		RETURNING id::text, filed_at::text`,
		co, r.Form, r.Jurisdiction, r.PeriodStart, r.PeriodEnd, r.Sales.String(), r.OutputTax.String(),
		r.InputTax.String(), r.NetTax.String(), r.PriorLines, string(tx.UserID())).Scan(&r.ID, &r.FiledAt); err != nil {
		return Return{}, fmt.Errorf("tax: file return: %w", err)
	}
	for _, l := range r.Lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tax.return_lines (company_id, return_id, line_id) VALUES ($1, $2, $3)`,
			co, r.ID, l.LineID); err != nil {
			return Return{}, fmt.Errorf("tax: file return line: %w", err)
		}
	}
	r.Status = "filed"
	return r, nil
}

const returnCols = `id::text, form, jurisdiction, period_start::text, period_end::text, status,
	sales::text, output_tax::text, input_tax::text, net_tax::text, prior_lines, filed_at::text,
	COALESCE(payment_date::text, ''), payment_account, COALESCE(payment_entry_id::text, '')`

func scanReturn(row interface{ Scan(...any) error }) (Return, error) {
	var r Return
	var sales, out, in, net string
	err := row.Scan(&r.ID, &r.Form, &r.Jurisdiction, &r.PeriodStart, &r.PeriodEnd, &r.Status,
		&sales, &out, &in, &net, &r.PriorLines, &r.FiledAt, &r.PaymentDate, &r.PaymentAccount, &r.PaymentEntryID)
	r.Sales, r.OutputTax, r.InputTax, r.NetTax = money(sales), money(out), money(in), money(net)
	r.Codes = []ReturnCode{}
	return r, err
}

// List returns the filed returns, newest first.
func (s *Service) List(ctx context.Context, tx platform.Tx) ([]Return, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+returnCols+` FROM tax.returns
		WHERE company_id = $1 ORDER BY period_end DESC, form, jurisdiction`, string(tx.CompanyID()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Return{}
	for rows.Next() {
		r, err := scanReturn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) get(ctx context.Context, tx platform.Tx, id string, lock bool) (Return, error) {
	q := `SELECT ` + returnCols + ` FROM tax.returns WHERE company_id = $1 AND id::text = $2`
	if lock {
		q += ` FOR UPDATE`
	}
	r, err := scanReturn(tx.QueryRowContext(ctx, q, string(tx.CompanyID()), id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, Refuse("tax.return_not_found", "tax: no such return")
	}
	return r, err
}

// Unfile withdraws the latest filed (unpaid) return of its form, so it can
// be prepared again.
func (s *Service) Unfile(ctx context.Context, tx platform.Tx, id string) error {
	r, err := s.get(ctx, tx, id, true)
	if err != nil {
		return err
	}
	if r.Status != "filed" {
		return Refuse("tax.return_paid", "tax: the return is paid; it cannot be withdrawn")
	}
	var later bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM tax.returns WHERE company_id = $1 AND form = $2 AND jurisdiction = $3
		               AND period_end > $4::date)`,
		string(tx.CompanyID()), r.Form, r.Jurisdiction, r.PeriodEnd).Scan(&later); err != nil {
		return err
	}
	if later {
		return Refuse("tax.return_not_latest", "tax: only the latest %s return can be withdrawn", r.Form)
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM tax.returns WHERE company_id = $1 AND id = $2::uuid`,
		string(tx.CompanyID()), r.ID)
	return err
}

// PaymentInput records the payment (or the refund received) of a return.
type PaymentInput struct {
	Date        string `json:"date"`
	AccountCode string `json:"account_code"` // the bank / cash account
}

// Pay posts the payment or refund of a filed return: each tax account of
// its lines is cleared of what the return reported (the payable debited, the
// receivable credited) and the net goes to the bank account, credited for a
// payment, debited for a refund.
func (s *Service) Pay(ctx context.Context, tx platform.Tx, id string, in PaymentInput) (Return, error) {
	r, err := s.get(ctx, tx, id, true)
	if err != nil {
		return r, err
	}
	if r.Status != "filed" {
		return r, Refuse("tax.return_paid", "tax: the return is already paid")
	}
	if !dateRe.MatchString(in.Date) {
		return r, Refuse("tax.bad_date", "tax: the payment date is YYYY-MM-DD")
	}
	co := string(tx.CompanyID())
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return r, err
	}
	// The remittance is in the base currency: a bank-module account in the
	// base currency qualifies, AR / AP control accounts do not.
	_, err = glapi.CheckAccount(ctx, tx, in.AccountCode, glapi.Requirement{
		Types: []glapi.AccountType{glapi.AccountAsset}, Control: glapi.OpenControl, Currency: base})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		return r, Refuse("tax.bad_payment_account", "tax: pay from an active, postable asset account (bank / cash) in %s", base)
	}
	if err != nil {
		return r, err
	}

	// Per tax account: the base balance the return's lines left on it.
	rows, err := tx.QueryContext(ctx, `
		SELECT a.code, SUM(l.base_debit - l.base_credit)::text
		FROM tax.return_lines rl
		JOIN gl.journal_lines l ON l.company_id = rl.company_id AND l.id = rl.line_id
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE rl.company_id = $1 AND rl.return_id = $2::uuid
		GROUP BY a.code ORDER BY a.code`, co, r.ID)
	if err != nil {
		return r, err
	}
	one := platform.NewMoneyFromInt(1)
	zero := platform.ZeroMoney()
	var lines []glapi.Line
	var net platform.Money // debit balance cleared: positive means the bank pays out
	for rows.Next() {
		var code, bal string
		if err := rows.Scan(&code, &bal); err != nil {
			_ = rows.Close()
			return r, err
		}
		b := money(bal) // debit - credit left on the account
		if b.IsZero() {
			continue
		}
		l := glapi.Line{AccountCode: code, Currency: base, Rate: one}
		if b.Cmp(zero) > 0 { // a debit balance (input tax): credit it
			l.Credit, l.BaseCredit = b, b
		} else { // a credit balance (output tax): debit it
			l.Debit, l.BaseDebit = zero.Sub(b), zero.Sub(b)
		}
		net = net.Sub(b)
		lines = append(lines, l)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return r, err
	}
	if !net.IsZero() {
		l := glapi.Line{AccountCode: in.AccountCode, Currency: base, Rate: one}
		if net.Cmp(zero) > 0 {
			l.Credit, l.BaseCredit = net, net
		} else {
			l.Debit, l.BaseDebit = zero.Sub(net), zero.Sub(net)
		}
		lines = append(lines, l)
	}
	var entryID string
	if len(lines) > 0 {
		memo := fmt.Sprintf("%s return %s – %s", r.Form, r.PeriodStart, r.PeriodEnd)
		if r.Form == FormPST {
			memo = fmt.Sprintf("PST (%s) return %s – %s", r.Jurisdiction, r.PeriodStart, r.PeriodEnd)
		}
		if net.Cmp(zero) < 0 {
			memo += " (refund)"
		}
		posted, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "tax:return:" + r.ID + ":pay",
			Source:         glapi.SourceRef{Module: "tax", ID: r.ID},
			EntryDate:      platform.Date(in.Date),
			EntryType:      glapi.EntryNormal,
			Memo:           memo,
			Lines:          lines,
		})
		if err != nil {
			return r, err
		}
		entryID = posted.EntryID
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tax.returns SET status = 'paid', payment_date = $3::date, payment_account = $4,
		       payment_entry_id = NULLIF($5, '')::uuid
		WHERE company_id = $1 AND id = $2::uuid`, co, r.ID, in.Date, in.AccountCode, entryID); err != nil {
		return r, err
	}
	return s.get(ctx, tx, r.ID, false)
}

func money(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return platform.ZeroMoney()
	}
	return m
}
