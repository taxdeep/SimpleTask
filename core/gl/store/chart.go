// Chart of accounts store: list / create / update / deactivate / reactivate,
// with each account's balance, its system roles and the safeguards that keep
// the modules and the closes working.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// List returns every account for the transaction's company, ordered by code,
// with its balance on the basis the reports use: a balance-sheet account
// (asset, liability, equity) shows its cumulative balance; an income or
// expense account shows the current fiscal year to date, closing entries
// excluded (so the month-end close does not zero what the user sees). The
// current fiscal year is the one of the period containing today, falling back
// to the calendar year. The explicit company_id filter is the second line of
// defence behind RLS (ADR 3).
func (s *Store) List(ctx context.Context, tx platform.Tx) ([]glapi.ChartAccount, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH fy AS (
		    SELECT COALESCE(
		        (SELECT fiscal_year FROM gl.periods
		         WHERE company_id = $1 AND CURRENT_DATE BETWEEN start_date AND end_date
		         ORDER BY start_date LIMIT 1),
		        extract(year FROM CURRENT_DATE)::int) AS y
		), t AS (
		    SELECT l.account_id,
		           SUM(l.base_debit)  FILTER (WHERE a2.type NOT IN ('income', 'expense')
		                                         OR (e.fiscal_year = fy.y AND e.entry_type <> 'closing')) AS debit,
		           SUM(l.base_credit) FILTER (WHERE a2.type NOT IN ('income', 'expense')
		                                         OR (e.fiscal_year = fy.y AND e.entry_type <> 'closing')) AS credit
		    FROM gl.journal_lines l
		    JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		    JOIN gl.accounts a2 ON a2.id = l.account_id
		    CROSS JOIN fy
		    WHERE l.company_id = $1
		    GROUP BY l.account_id
		)
		SELECT a.id::text, a.code, a.name, a.type::text, a.currency,
		       a.is_postable, a.control_module, a.is_active,
		       a.report_group, COALESCE(p.code, ''),
		       COALESCE(t.debit, 0)::text,
		       COALESCE(t.credit, 0)::text,
		       COALESCE((SELECT string_agg(r.role, ',' ORDER BY r.role) FROM gl.account_roles r
		                 WHERE r.company_id = a.company_id AND r.account_id = a.id), ''),
		       a.version
		FROM gl.accounts a
		LEFT JOIN t ON t.account_id = a.id
		LEFT JOIN gl.accounts p ON p.id = a.parent_id
		WHERE a.company_id = $1
		ORDER BY a.code`, string(tx.CompanyID()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []glapi.ChartAccount
	for rows.Next() {
		var a glapi.ChartAccount
		var typ, group, debit, credit, roles string
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &typ, &a.Currency,
			&a.IsPostable, &a.ControlModule, &a.IsActive, &group, &a.ParentCode,
			&debit, &credit, &roles, &a.Version); err != nil {
			return nil, err
		}
		a.Type, a.ReportGroup = glapi.AccountType(typ), glapi.ReportGroup(group)
		a.Debit = mustMoney(debit)
		a.Credit = mustMoney(credit)
		a.Balance = a.Debit.Sub(a.Credit)
		if roles != "" {
			a.Roles = strings.Split(roles, ",")
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Create adds a new account. The code must be unique within the company; the
// currency defaults to the company's base currency.
func (s *Store) Create(ctx context.Context, tx platform.Tx, in glapi.ChartInput) (glapi.ChartAccount, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_required", "gl: code and name are required")
	}
	if !validAccountType(in.Type) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.bad_account_type", "gl: unknown account type %q", in.Type)
	}
	cur, err := glapi.AccountCurrency(ctx, tx, string(in.Type), in.Currency)
	if err != nil {
		return glapi.ChartAccount{}, err
	}
	in.Currency = cur
	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM gl.accounts WHERE company_id = $1 AND code = $2)`,
		string(tx.CompanyID()), in.Code).Scan(&exists); err != nil {
		return glapi.ChartAccount{}, err
	}
	if exists {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_exists", "gl: account %s already exists", in.Code)
	}
	parentID, group, err := s.placement(ctx, tx, in, "", false)
	if err != nil {
		return glapi.ChartAccount{}, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, created_by,
		                         report_group, parent_id)
		VALUES ($1, $2, $3, $4::gl_account_type, $5, $6, NULLIF($7, '')::uuid, $8, NULLIF($9, '')::uuid)`,
		string(tx.CompanyID()), in.Code, in.Name, string(in.Type),
		in.Currency, in.IsPostable, string(tx.UserID()), string(group), parentID)
	if isUniqueViolation(err) {
		// Created concurrently since the check above.
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_exists", "gl: account %s already exists", in.Code)
	}
	if err != nil {
		return glapi.ChartAccount{}, fmt.Errorf("gl: create account: %w", err)
	}
	return s.chartAccount(ctx, tx, in.Code)
}

// chartAccount reads one account as Create and Update return it (without
// balance or roles).
func (s *Store) chartAccount(ctx context.Context, tx platform.Tx, code string) (glapi.ChartAccount, error) {
	var a glapi.ChartAccount
	var typ, group string
	err := tx.QueryRowContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.type::text, a.currency, a.is_postable,
		       a.control_module, a.is_active, a.report_group, COALESCE(p.code, ''), a.version
		FROM gl.accounts a
		LEFT JOIN gl.accounts p ON p.id = a.parent_id
		WHERE a.company_id = $1 AND a.code = $2`,
		string(tx.CompanyID()), code).
		Scan(&a.ID, &a.Code, &a.Name, &typ, &a.Currency, &a.IsPostable,
			&a.ControlModule, &a.IsActive, &group, &a.ParentCode, &a.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	if err != nil {
		return a, fmt.Errorf("gl: read account: %w", err)
	}
	a.Type, a.ReportGroup = glapi.AccountType(typ), glapi.ReportGroup(group)
	a.Balance, a.Debit, a.Credit = platform.ZeroMoney(), platform.ZeroMoney(), platform.ZeroMoney()
	return a, nil
}

// placement checks where an account goes in the reports and returns its
// parent's id ("" for none) and its report group ("" to infer it). selfID is
// the account being updated ("" when creating); hasChildren whether it has
// sub-accounts. Sub-accounts are one level deep: a parent is a top-level
// account of the same type, an account with sub-accounts cannot become
// one, and a sub-account takes its parent's group.
func (s *Store) placement(ctx context.Context, tx platform.Tx, in glapi.ChartInput, selfID string, hasChildren bool) (string, glapi.ReportGroup, error) {
	group := glapi.ReportGroup(strings.TrimSpace(string(in.ReportGroup)))
	if group != "" && !glapi.GroupOf(in.Type, group) {
		return "", "", gl_domain.Refuse("gl.bad_report_group",
			"gl: %q is not a report group of %s accounts", group, in.Type)
	}
	parent := strings.TrimSpace(in.ParentCode)
	if parent == "" {
		return "", group, nil
	}
	if hasChildren {
		return "", "", gl_domain.Refuse("gl.parent_has_children",
			"gl: an account with sub-accounts cannot become a sub-account")
	}
	var pid, ptype, pgroup, pparent string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, type::text, report_group, COALESCE(parent_id::text, '')
		FROM gl.accounts WHERE company_id = $1 AND code = $2`,
		string(tx.CompanyID()), parent).Scan(&pid, &ptype, &pgroup, &pparent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", gl_domain.Refuse("gl.bad_parent", "gl: parent account %s does not exist", parent)
	}
	if err != nil {
		return "", "", fmt.Errorf("gl: parent account: %w", err)
	}
	switch {
	case pid == selfID:
		return "", "", gl_domain.Refuse("gl.bad_parent", "gl: an account cannot be its own parent")
	case pparent != "":
		return "", "", gl_domain.Refuse("gl.parent_is_sub",
			"gl: %s is itself a sub-account; sub-accounts are one level deep", parent)
	case glapi.AccountType(ptype) != in.Type:
		return "", "", gl_domain.Refuse("gl.parent_type",
			"gl: parent %s is a %s account; a sub-account has its parent's type", parent, ptype)
	}
	return pid, glapi.ReportGroup(pgroup), nil
}

// isUniqueViolation reports a PostgreSQL unique_violation (23505).
func isUniqueViolation(err error) bool {
	var se interface{ SQLState() string }
	return err != nil && errors.As(err, &se) && se.SQLState() == "23505"
}

func validAccountType(t glapi.AccountType) bool {
	switch t {
	case glapi.AccountAsset, glapi.AccountLiability, glapi.AccountEquity, glapi.AccountIncome, glapi.AccountExpense:
		return true
	}
	return false
}

// accountState is what the safeguards of Update and Deactivate look at.
type accountState struct {
	ID, Type, Currency, ControlModule string
	IsPostable, IsActive              bool
	Used                              bool           // has journal lines
	Net                               platform.Money // all-time debit - credit
	ReportGroup                       string
	ParentID                          string
	ActiveChildren, Children          int
	Version                           int64
}

// accountState loads an account and its use, locking the row so a posting
// (which share-locks it, see AccountByCode) and the change cannot interleave
// unseen.
func (s *Store) accountState(ctx context.Context, tx platform.Tx, code string) (accountState, error) {
	var st accountState
	var net string
	err := tx.QueryRowContext(ctx, `
		SELECT a.id::text, a.type::text, a.currency, a.control_module, a.is_postable, a.is_active,
		       EXISTS(SELECT 1 FROM gl.journal_lines l WHERE l.company_id = a.company_id AND l.account_id = a.id),
		       COALESCE((SELECT SUM(b.debit_total - b.credit_total) FROM gl.balances b
		                 WHERE b.company_id = a.company_id AND b.account_id = a.id), 0)::text,
		       a.report_group, COALESCE(a.parent_id::text, ''),
		       (SELECT count(*) FILTER (WHERE c.is_active) FROM gl.accounts c
		        WHERE c.company_id = a.company_id AND c.parent_id = a.id),
		       (SELECT count(*) FROM gl.accounts c
		        WHERE c.company_id = a.company_id AND c.parent_id = a.id), a.version
		FROM gl.accounts a
		WHERE a.company_id = $1 AND a.code = $2
		FOR UPDATE OF a`, string(tx.CompanyID()), code).
		Scan(&st.ID, &st.Type, &st.Currency, &st.ControlModule, &st.IsPostable, &st.IsActive, &st.Used, &net,
			&st.ReportGroup, &st.ParentID, &st.ActiveChildren, &st.Children, &st.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	if err != nil {
		return st, fmt.Errorf("gl: load account: %w", err)
	}
	st.Net = mustMoney(net)
	return st, nil
}

// systemRoles returns the system roles the account plays: the roles recorded
// for it in gl.account_roles, plus every role the company has not recorded
// whose default code is this account's (glapi.RoleCode falls back to it).
func (s *Store) systemRoles(ctx context.Context, tx platform.Tx, accountID, code string) ([]glapi.Role, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT role, account_id::text FROM gl.account_roles WHERE company_id = $1`,
		string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("gl: account roles: %w", err)
	}
	defer rows.Close()
	recorded := map[glapi.Role]string{}
	for rows.Next() {
		var r, id string
		if err := rows.Scan(&r, &id); err != nil {
			return nil, err
		}
		recorded[glapi.Role(r)] = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []glapi.Role
	for _, spec := range glapi.Roles {
		id, ok := recorded[spec.Role]
		if (ok && id == accountID) || (!ok && spec.DefaultCode == code) {
			out = append(out, spec.Role)
		}
	}
	return out, nil
}

// refuseSystem refuses a change to an account that plays a system role.
func refuseSystem(code string, roles []glapi.Role, what string) error {
	for _, r := range roles {
		if r == glapi.RoleCurrentEarnings || r == glapi.RoleRetainedEarnings {
			return gl_domain.Refuse("gl.account_closing_target",
				"gl: %s receives the period closes (%s); %s", code, r, what)
		}
	}
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	return gl_domain.Refuse("gl.account_system",
		"gl: %s is a system account (%s); %s", code, strings.Join(names, ", "), what)
}

// refuseReferenced refuses a change to an account the modules refer to.
func (s *Store) refuseReferenced(ctx context.Context, tx platform.Tx, code, what string) error {
	refs, err := glapi.AccountReferences(ctx, tx, code)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		return gl_domain.Refuse("gl.account_referenced",
			"gl: %s is used by %s; %s", code, strings.Join(refs, "; "), what)
	}
	return nil
}

// Update edits name / type / currency / postable for an existing account.
// Empty type or currency keep the current value. Safeguards:
//   - a control account (owned by a module) keeps its type, currency and
//     postable flag; only its name may change;
//   - an account with postings keeps its type and currency, which its history
//     (and the reports and closes built on it) were recorded under;
//   - a system account (AR / AP control, closing targets, opening balance
//     equity, exchange gain or loss, default cash, tax fallbacks) keeps its
//     type, currency and postable flag;
//   - an account a module refers to (tax code, settings, reconciliation in
//     progress) keeps its type, currency and postable flag;
//   - an account with a balance stays postable, or the balance could never
//     be cleared.
func (s *Store) Update(ctx context.Context, tx platform.Tx, code string, in glapi.ChartInput) (glapi.ChartAccount, error) {
	cur, err := s.accountState(ctx, tx, code)
	if err != nil {
		return glapi.ChartAccount{}, err
	}
	if in.Version != 0 && in.Version != cur.Version {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.version_conflict", "gl: %s was changed by someone else; reload it", code)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_required", "gl: name is required")
	}
	if in.Type == "" {
		in.Type = glapi.AccountType(cur.Type)
	}
	if !validAccountType(in.Type) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.bad_account_type", "gl: unknown account type %q", in.Type)
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.Currency == "" {
		in.Currency = cur.Currency
	}
	typeChanged := string(in.Type) != cur.Type
	curChanged := in.Currency != cur.Currency
	unpostable := cur.IsPostable && !in.IsPostable
	if cur.ControlModule != "" && (typeChanged || curChanged || in.IsPostable != cur.IsPostable) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_control",
			"gl: %s is a control account of the %s module; only its name may change", code, cur.ControlModule)
	}
	if typeChanged || curChanged || unpostable {
		roles, err := s.systemRoles(ctx, tx, cur.ID, code)
		if err != nil {
			return glapi.ChartAccount{}, err
		}
		if len(roles) > 0 {
			return glapi.ChartAccount{}, refuseSystem(code, roles, "its type, currency and postable flag cannot change")
		}
	}
	if cur.Used && (typeChanged || curChanged) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_in_use",
			"gl: %s has postings; its type and currency cannot change", code)
	}
	if typeChanged || curChanged || unpostable {
		if err := s.refuseReferenced(ctx, tx, code, "its type, currency and postable flag cannot change"); err != nil {
			return glapi.ChartAccount{}, err
		}
	}
	if typeChanged || curChanged {
		if _, err := glapi.AccountCurrency(ctx, tx, string(in.Type), in.Currency); err != nil {
			return glapi.ChartAccount{}, err
		}
	}
	if unpostable && !cur.Net.IsZero() {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_has_balance",
			"gl: %s has a balance of %s; it must stay postable", code, cur.Net)
	}
	if typeChanged && cur.Children > 0 {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_has_children",
			"gl: %s has sub-accounts; its type cannot change", code)
	}
	if in.ReportGroup == "" && !typeChanged {
		in.ReportGroup = glapi.ReportGroup(cur.ReportGroup)
	}
	parentID, group, err := s.placement(ctx, tx, in, cur.ID, cur.Children > 0)
	if err != nil {
		return glapi.ChartAccount{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts
		SET name = $2, type = $3::gl_account_type, currency = $4,
		    is_postable = $5, report_group = $7, parent_id = NULLIF($8, '')::uuid,
		    version = version + 1
		WHERE company_id = $1 AND code = $6`,
		string(tx.CompanyID()), in.Name, string(in.Type), in.Currency,
		in.IsPostable, code, string(group), parentID); err != nil {
		return glapi.ChartAccount{}, fmt.Errorf("gl: update account: %w", err)
	}
	// Sub-accounts follow their parent's group.
	if cur.Children > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE gl.accounts c SET report_group = p.report_group, version = c.version + 1
			FROM gl.accounts p
			WHERE c.company_id = $1 AND p.id = $2::uuid AND c.parent_id = p.id
			  AND c.report_group <> p.report_group`,
			string(tx.CompanyID()), cur.ID); err != nil {
			return glapi.ChartAccount{}, fmt.Errorf("gl: sub-account groups: %w", err)
		}
	}
	return s.chartAccount(ctx, tx, code)
}

// Deactivate soft-deletes an account. It never touches gl.balances or
// journal lines, which stay immutable. Refused for: a control account, a
// system account, an account a module refers to, an account with a non-zero
// balance (an inactive account takes no postings, so the balance could never
// be cleared) and an income / expense account with a non-zero net in a
// period the year-end close has not closed (the month-end or year-end close
// would have to post to it).
func (s *Store) Deactivate(ctx context.Context, tx platform.Tx, code string) error {
	cur, err := s.accountState(ctx, tx, code)
	if err != nil {
		return err
	}
	if !cur.IsActive {
		return nil
	}
	if cur.ControlModule != "" {
		return gl_domain.Refuse("gl.account_control",
			"gl: %s is a control account of the %s module and cannot be deactivated", code, cur.ControlModule)
	}
	if cur.ActiveChildren > 0 {
		return gl_domain.Refuse("gl.account_has_children",
			"gl: %s has active sub-accounts; deactivate or move them first", code)
	}
	roles, err := s.systemRoles(ctx, tx, cur.ID, code)
	if err != nil {
		return err
	}
	if len(roles) > 0 {
		return refuseSystem(code, roles, "it cannot be deactivated")
	}
	if !cur.Net.IsZero() {
		return gl_domain.Refuse("gl.account_has_balance",
			"gl: %s has a balance of %s; clear it before deactivating", code, cur.Net)
	}
	if cur.Type == "income" || cur.Type == "expense" {
		var open bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
			    SELECT 1 FROM gl.balances b JOIN gl.periods p ON p.id = b.period_id
			    WHERE b.company_id = $1 AND b.account_id = $2::uuid AND p.status <> 'closed'
			    GROUP BY b.period_id
			    HAVING SUM(b.debit_total - b.credit_total) <> 0)`,
			string(tx.CompanyID()), cur.ID).Scan(&open); err != nil {
			return fmt.Errorf("gl: period balances: %w", err)
		}
		if open {
			return gl_domain.Refuse("gl.account_has_period_balance",
				"gl: %s has a balance in a period not yet closed; the close must post to it, so close the period first", code)
		}
	}
	if err := s.refuseReferenced(ctx, tx, code, "it cannot be deactivated"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET is_active = FALSE, version = version + 1
		WHERE company_id = $1 AND code = $2`, string(tx.CompanyID()), code); err != nil {
		return fmt.Errorf("gl: deactivate account: %w", err)
	}
	return nil
}

// Reactivate makes an inactive account usable again (postings, reversals of
// entries that used it). Reactivating an active account is a no-op.
func (s *Store) Reactivate(ctx context.Context, tx platform.Tx, code string) error {
	cur, err := s.accountState(ctx, tx, code)
	if err != nil {
		return err
	}
	if cur.IsActive {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET is_active = TRUE, version = version + 1
		WHERE company_id = $1 AND code = $2`, string(tx.CompanyID()), code); err != nil {
		return fmt.Errorf("gl: reactivate account: %w", err)
	}
	return nil
}

// Roles lists the system account roles with the account playing each (the
// recorded one, else the role's default code when that account exists).
func (s *Store) Roles(ctx context.Context, tx platform.Tx) ([]glapi.RoleAssignment, error) {
	out := make([]glapi.RoleAssignment, 0, len(glapi.Roles))
	for _, spec := range glapi.Roles {
		code, err := glapi.RoleCode(ctx, tx, spec.Role)
		if err != nil {
			return nil, err
		}
		ra := glapi.RoleAssignment{Role: spec.Role, Type: spec.Type, Editable: spec.Editable, Code: code}
		err = tx.QueryRowContext(ctx, `
			SELECT name FROM gl.accounts WHERE company_id = $1 AND code = $2`,
			string(tx.CompanyID()), code).Scan(&ra.Name)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		out = append(out, ra)
	}
	return out, nil
}

// SetRole points an editable role at another account: an active, postable,
// non-control account of the role's type in the base currency.
func (s *Store) SetRole(ctx context.Context, tx platform.Tx, role glapi.Role, code string) error {
	spec, ok := glapi.SpecOf(role)
	if !ok {
		return gl_domain.Refuse("gl.bad_role", "gl: unknown account role %q", role)
	}
	if !spec.Editable {
		return gl_domain.Refuse("gl.role_fixed", "gl: the %s account cannot be reassigned", role)
	}
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return err
	}
	// The default cash account may be a bank account (receipts and payments
	// go to bank accounts too); every other role needs a plain account.
	control := glapi.NoControl
	if role == glapi.RoleDefaultCash {
		control = glapi.OpenControl
	}
	acc, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
		Types: []glapi.AccountType{spec.Type}, Control: control})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		return gl_domain.Refuse("gl.bad_role_account", "gl: %s", p.Msg)
	}
	if err != nil {
		return err
	}
	if acc.Currency != base {
		return gl_domain.Refuse("gl.bad_role_account", "gl: the %s account must be in the base currency %s", role, base)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gl.account_roles (company_id, role, account_id) VALUES ($1, $2, $3::uuid)
		ON CONFLICT (company_id, role) DO UPDATE SET account_id = EXCLUDED.account_id`,
		string(tx.CompanyID()), string(role), acc.ID); err != nil {
		return fmt.Errorf("gl: set role %s: %w", role, err)
	}
	return nil
}
