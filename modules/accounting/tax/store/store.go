// Package tax_store implements tax.Store against PostgreSQL, and the tax code
// maintenance (list / create / update).
package tax_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/tax"
)

// Store implements tax.Store.
type Store struct{}

// New constructs the tax store.
func New() *Store { return &Store{} }

var _ tax.Store = (*Store)(nil)

const codeCols = `id::text, code, name, tax_type, jurisdiction, rate::text, recoverable_pct::text,
	creditable_mechanism, reporting_form, sales_account, purchase_account,
	COALESCE(effective_from::text, ''), COALESCE(effective_to::text, ''), is_active, is_group, version`

// useCol says whether journal lines carry the code (for maintenance only:
// the calculator does not need it).
const useCol = `, EXISTS (SELECT 1 FROM gl.journal_lines l WHERE l.company_id = c.company_id AND l.tax_code = c.code)`

func scanCode(row interface{ Scan(...any) error }, withUse bool) (tax.TaxCode, error) {
	var c tax.TaxCode
	var rate, pct string
	dest := []any{&c.ID, &c.Code, &c.Name, &c.TaxType, &c.Jurisdiction, &rate, &pct,
		&c.CreditableMechanism, &c.ReportingForm, &c.SalesAccount, &c.PurchaseAccount,
		&c.EffectiveFrom, &c.EffectiveTo, &c.IsActive, &c.IsGroup, &c.Version}
	if withUse {
		dest = append(dest, &c.InUse)
	}
	if err := row.Scan(dest...); err != nil {
		return c, err
	}
	var ok bool
	if c.Rate, ok = platform.NewMoneyFromString(rate); !ok {
		return c, errors.New("tax: bad rate " + rate)
	}
	if c.RecoverablePct, ok = platform.NewMoneyFromString(pct); !ok {
		return c, errors.New("tax: bad recoverable_pct " + pct)
	}
	return c, nil
}

// Code loads a code, active or not, with the components of a group.
func (s *Store) Code(ctx context.Context, tx platform.Tx, code string) (tax.TaxCode, error) {
	return s.load(ctx, tx, code, false)
}

func (s *Store) load(ctx context.Context, tx platform.Tx, code string, withUse bool) (tax.TaxCode, error) {
	cols := codeCols
	if withUse {
		cols += useCol
	}
	c, err := scanCode(tx.QueryRowContext(ctx, `
		SELECT `+cols+` FROM tax.codes c
		WHERE c.company_id = $1 AND c.code = $2`, string(tx.CompanyID()), code), withUse)
	if errors.Is(err, sql.ErrNoRows) {
		return c, tax.ErrTaxCodeNotFound
	}
	if err != nil {
		return c, err
	}
	if c.IsGroup {
		if c.Parts, err = s.parts(ctx, tx, c.Code); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (s *Store) parts(ctx context.Context, tx platform.Tx, group string) ([]tax.TaxCode, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+codeCols+` FROM tax.code_parts p
		JOIN tax.codes c ON c.company_id = p.company_id AND c.code = p.part_code
		WHERE p.company_id = $1 AND p.group_code = $2
		ORDER BY p.seq`, string(tx.CompanyID()), group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tax.TaxCode
	for rows.Next() {
		c, err := scanCode(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// List returns the company's codes (only the active ones unless all), groups
// with their parts, ordered by type then code.
func (s *Store) List(ctx context.Context, tx platform.Tx, all bool) ([]tax.TaxCode, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+codeCols+useCol+` FROM tax.codes c
		WHERE c.company_id = $1 AND ($2 OR c.is_active)
		ORDER BY c.is_group, c.tax_type, c.code`, string(tx.CompanyID()), all)
	if err != nil {
		return nil, err
	}
	var out []tax.TaxCode
	for rows.Next() {
		c, err := scanCode(rows, true)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].IsGroup {
			if out[i].Parts, err = s.parts(ctx, tx, out[i].Code); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

var (
	codeRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,32}$`)
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// normalized is a validated single (non-group) definition.
type normalized struct {
	typ, juris, mech, form string
	rate, pct              platform.Money
}

func normalize(ctx context.Context, tx platform.Tx, in *tax.CodeInput) (normalized, error) {
	var n normalized
	n.typ = strings.ToUpper(strings.TrimSpace(in.TaxType))
	switch n.typ {
	case "GST", "HST":
		n.juris, n.form = "CRA", "GST34"
	case "QST":
		n.juris, n.form = "QC", "QST"
	case "PST", "RST":
		n.juris, n.form = strings.ToUpper(strings.TrimSpace(in.Jurisdiction)), "PST"
		if n.juris == "" || n.juris == "CRA" || n.juris == "QC" {
			return n, tax.Refuse("tax.bad_jurisdiction", "tax: a %s code needs its province (BC, SK, MB…)", n.typ)
		}
	default:
		return n, tax.Refuse("tax.bad_type", "tax: type must be GST, HST, PST, RST or QST")
	}
	var ok bool
	n.rate, ok = platform.NewMoneyFromString(strings.TrimSpace(in.Rate))
	if !ok || n.rate.Cmp(platform.ZeroMoney()) < 0 || n.rate.Cmp(platform.NewMoneyFromInt(1)) >= 0 {
		return n, tax.Refuse("tax.bad_rate", "tax: rate must be a fraction from 0 to below 1 (0.05 for 5%%)")
	}
	if strings.TrimSpace(in.RecoverablePct) == "" {
		in.RecoverablePct = "0"
	}
	n.pct, ok = platform.NewMoneyFromString(strings.TrimSpace(in.RecoverablePct))
	if !ok || n.pct.Cmp(platform.ZeroMoney()) < 0 || n.pct.Cmp(platform.NewMoneyFromInt(1)) > 0 {
		return n, tax.Refuse("tax.bad_recoverable", "tax: the recoverable share must be from 0 to 1")
	}
	if (n.typ == "PST" || n.typ == "RST") && !n.pct.IsZero() {
		return n, tax.Refuse("tax.bad_recoverable", "tax: PST / RST is not recoverable")
	}
	switch {
	case n.pct.IsZero():
		n.mech = "NONE"
	case n.typ == "QST":
		n.mech = "ITR"
	default:
		n.mech = "ITC"
	}
	in.SalesAccount = strings.TrimSpace(in.SalesAccount)
	in.PurchaseAccount = strings.TrimSpace(in.PurchaseAccount)
	if err := checkAccount(ctx, tx, in.SalesAccount, "liability", "tax.bad_sales_account"); err != nil {
		return n, err
	}
	if n.pct.IsZero() {
		in.PurchaseAccount = ""
	} else if err := checkAccount(ctx, tx, in.PurchaseAccount, "asset", "tax.bad_purchase_account"); err != nil {
		return n, err
	}
	return n, nil
}

// checkAccount: the account must exist, be active, postable, of the type,
// and not a module's control account.
func checkAccount(ctx context.Context, tx platform.Tx, code, typ, errCode string) error {
	if code == "" {
		return tax.Refuse(errCode, "tax: choose the %s account", typ)
	}
	_, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
		Types: []glapi.AccountType{glapi.AccountType(typ)}, Control: glapi.NoControl})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		return tax.Refuse(errCode, "tax: account %s must be an active, postable %s account (not a control account)", code, typ)
	}
	return err
}

func checkDates(in *tax.CodeInput) error {
	in.EffectiveFrom, in.EffectiveTo = strings.TrimSpace(in.EffectiveFrom), strings.TrimSpace(in.EffectiveTo)
	for _, d := range []string{in.EffectiveFrom, in.EffectiveTo} {
		if d != "" && !dateRe.MatchString(d) {
			return tax.Refuse("tax.bad_date", "tax: dates are YYYY-MM-DD")
		}
	}
	if in.EffectiveFrom != "" && in.EffectiveTo != "" && in.EffectiveTo < in.EffectiveFrom {
		return tax.Refuse("tax.bad_date", "tax: the code must take effect before it ends")
	}
	return nil
}

// groupParts validates the parts of a group: existing, active, non-group
// codes, no two reported on the same return.
func (s *Store) groupParts(ctx context.Context, tx platform.Tx, parts []string) ([]tax.TaxCode, error) {
	if len(parts) < 2 {
		return nil, tax.Refuse("tax.bad_group", "tax: a group needs at least two component codes")
	}
	seen := map[string]bool{}
	var out []tax.TaxCode
	for _, p := range parts {
		c, err := s.Code(ctx, tx, strings.TrimSpace(p))
		if errors.Is(err, tax.ErrTaxCodeNotFound) {
			return nil, tax.Refuse("tax.bad_group", "tax: no tax code %s", p)
		}
		if err != nil {
			return nil, err
		}
		if c.IsGroup || !c.IsActive {
			return nil, tax.Refuse("tax.bad_group", "tax: component %s must be an active single code", c.Code)
		}
		// Each part is a different authority's tax: two parts reported on
		// the same return (GST and HST, two BC PSTs) would charge it twice.
		key := c.ReportingForm + "/" + c.Jurisdiction
		if seen[key] {
			return nil, tax.Refuse("tax.bad_group", "tax: a group cannot hold two taxes of one return (%s %s)", c.ReportingForm, c.Jurisdiction)
		}
		seen[key] = true
		out = append(out, c)
	}
	return out, nil
}

func sumRates(parts []tax.TaxCode) platform.Money {
	var r platform.Money
	for _, p := range parts {
		r = r.Add(p.Rate)
	}
	return r
}

func nullDate(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Create adds a code (single or group).
func (s *Store) Create(ctx context.Context, tx platform.Tx, in tax.CodeInput) (tax.TaxCode, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if !codeRe.MatchString(in.Code) {
		return tax.TaxCode{}, tax.Refuse("tax.bad_code", "tax: the code is 1–32 letters, digits, _ or -")
	}
	if in.Name == "" {
		return tax.TaxCode{}, tax.Refuse("tax.bad_name", "tax: the name is required")
	}
	if _, err := s.Code(ctx, tx, in.Code); err == nil {
		return tax.TaxCode{}, tax.Refuse("tax.code_exists", "tax: code %s already exists", in.Code)
	} else if !errors.Is(err, tax.ErrTaxCodeNotFound) {
		return tax.TaxCode{}, err
	}
	if err := checkDates(&in); err != nil {
		return tax.TaxCode{}, err
	}
	co := string(tx.CompanyID())
	if len(in.Parts) > 0 {
		parts, err := s.groupParts(ctx, tx, in.Parts)
		if err != nil {
			return tax.TaxCode{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate, recoverable_pct,
			                       creditable_mechanism, reporting_form, is_group, effective_from, effective_to)
			VALUES ($1, $2, $3, 'GROUP', '', $4, 0, 'NONE', '', TRUE, $5::date, $6::date)`,
			co, in.Code, in.Name, sumRates(parts).String(), nullDate(in.EffectiveFrom), nullDate(in.EffectiveTo)); err != nil {
			return tax.TaxCode{}, fmt.Errorf("tax: create group: %w", err)
		}
		for i, p := range parts {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO tax.code_parts (company_id, group_code, part_code, seq) VALUES ($1, $2, $3, $4)`,
				co, in.Code, p.Code, i+1); err != nil {
				return tax.TaxCode{}, fmt.Errorf("tax: create group part: %w", err)
			}
		}
		return s.Code(ctx, tx, in.Code)
	}
	n, err := normalize(ctx, tx, &in)
	if err != nil {
		return tax.TaxCode{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate, recoverable_pct,
		                       creditable_mechanism, reporting_form, sales_account, purchase_account,
		                       effective_from, effective_to)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::date, $13::date)`,
		co, in.Code, in.Name, n.typ, n.juris, n.rate.String(), n.pct.String(), n.mech, n.form,
		in.SalesAccount, in.PurchaseAccount, nullDate(in.EffectiveFrom), nullDate(in.EffectiveTo)); err != nil {
		return tax.TaxCode{}, fmt.Errorf("tax: create code: %w", err)
	}
	return s.Code(ctx, tx, in.Code)
}

// Update edits a code. Name, accounts, effective dates and the active flag
// may always change (they act on future postings only). The rate, type,
// province, recoverable share and a group's parts are what past documents
// were taxed under, so they change only while no journal line carries the
// code; afterwards, end the code (effective_to) and create a new one, as
// for a rate change. A code that is part of an active group stays active.
func (s *Store) Update(ctx context.Context, tx platform.Tx, code string, in tax.CodeInput) (tax.TaxCode, error) {
	// Two edits of a code take turns; the second reads what the first saved.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM tax.codes WHERE company_id = $1 AND code = $2 FOR UPDATE`,
		string(tx.CompanyID()), code); err != nil {
		return tax.TaxCode{}, err
	}
	cur, err := s.load(ctx, tx, code, true)
	if errors.Is(err, tax.ErrTaxCodeNotFound) {
		return cur, tax.Refuse("tax.code_not_found", "tax: no tax code %s", code)
	}
	if err != nil {
		return cur, err
	}
	if in.Version != 0 && in.Version != cur.Version {
		return cur, tax.Refuse("tax.version_conflict", "tax: %s was changed by someone else; reload it", code)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = cur.Name
	}
	if err := checkDates(&in); err != nil {
		return cur, err
	}
	active := cur.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	co := string(tx.CompanyID())
	if cur.IsActive && !active {
		var groups string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(string_agg(g.code, ', '), '') FROM tax.code_parts p
			JOIN tax.codes g ON g.company_id = p.company_id AND g.code = p.group_code AND g.is_active
			WHERE p.company_id = $1 AND p.part_code = $2`, co, code).Scan(&groups); err != nil {
			return cur, err
		}
		if groups != "" {
			return cur, tax.Refuse("tax.code_in_group", "tax: %s is a component of %s; deactivate the group first", code, groups)
		}
	}

	if cur.IsGroup {
		if len(in.Parts) > 0 && !sameParts(cur.Parts, in.Parts) {
			if cur.InUse {
				return cur, tax.Refuse("tax.code_in_use", "tax: %s is on posted documents; its components cannot change", code)
			}
			parts, err := s.groupParts(ctx, tx, in.Parts)
			if err != nil {
				return cur, err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM tax.code_parts WHERE company_id = $1 AND group_code = $2`, co, code); err != nil {
				return cur, err
			}
			for i, p := range parts {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO tax.code_parts (company_id, group_code, part_code, seq) VALUES ($1, $2, $3, $4)`,
					co, code, p.Code, i+1); err != nil {
					return cur, err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tax.codes SET rate = $3 WHERE company_id = $1 AND code = $2`,
				co, code, sumRates(parts).String()); err != nil {
				return cur, err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tax.codes SET name = $3, is_active = $4, effective_from = $5::date, effective_to = $6::date,
			       version = version + 1
			WHERE company_id = $1 AND code = $2`,
			co, code, in.Name, active, nullDate(in.EffectiveFrom), nullDate(in.EffectiveTo)); err != nil {
			return cur, fmt.Errorf("tax: update group: %w", err)
		}
		return s.Code(ctx, tx, code)
	}

	// Single code: blank fields keep their value.
	if strings.TrimSpace(in.TaxType) == "" {
		in.TaxType = cur.TaxType
	}
	if strings.TrimSpace(in.Jurisdiction) == "" {
		in.Jurisdiction = cur.Jurisdiction
	}
	if strings.TrimSpace(in.Rate) == "" {
		in.Rate = cur.Rate.String()
	}
	if strings.TrimSpace(in.RecoverablePct) == "" {
		in.RecoverablePct = cur.RecoverablePct.String()
	}
	if strings.TrimSpace(in.SalesAccount) == "" {
		in.SalesAccount = cur.SalesAccount
	}
	if strings.TrimSpace(in.PurchaseAccount) == "" {
		in.PurchaseAccount = cur.PurchaseAccount
	}
	n, err := normalize(ctx, tx, &in)
	if err != nil {
		return cur, err
	}
	changed := n.typ != cur.TaxType || n.juris != cur.Jurisdiction || !n.rate.Equal(cur.Rate) || !n.pct.Equal(cur.RecoverablePct)
	if changed && cur.InUse {
		return cur, tax.Refuse("tax.code_in_use",
			"tax: %s is on posted documents; its type, province, rate and recoverable share cannot change — end it (effective to) and create a new code", code)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tax.codes SET name = $3, tax_type = $4, jurisdiction = $5, rate = $6, recoverable_pct = $7,
		       creditable_mechanism = $8, reporting_form = $9, sales_account = $10, purchase_account = $11,
		       is_active = $12, effective_from = $13::date, effective_to = $14::date, version = version + 1
		WHERE company_id = $1 AND code = $2`,
		co, code, in.Name, n.typ, n.juris, n.rate.String(), n.pct.String(), n.mech, n.form,
		in.SalesAccount, in.PurchaseAccount, active, nullDate(in.EffectiveFrom), nullDate(in.EffectiveTo)); err != nil {
		return cur, fmt.Errorf("tax: update code: %w", err)
	}
	// A group's rate is the sum of its parts'.
	if _, err := tx.ExecContext(ctx, `
		UPDATE tax.codes g SET rate = (
		    SELECT COALESCE(SUM(c.rate), 0) FROM tax.code_parts p
		    JOIN tax.codes c ON c.company_id = p.company_id AND c.code = p.part_code
		    WHERE p.company_id = g.company_id AND p.group_code = g.code)
		WHERE g.company_id = $1 AND g.is_group AND g.code IN (
		    SELECT group_code FROM tax.code_parts WHERE company_id = $1 AND part_code = $2)`, co, code); err != nil {
		return cur, err
	}
	return s.Code(ctx, tx, code)
}

func sameParts(cur []tax.TaxCode, in []string) bool {
	if len(cur) != len(in) {
		return false
	}
	for i := range cur {
		if cur[i].Code != strings.TrimSpace(in[i]) {
			return false
		}
	}
	return true
}
