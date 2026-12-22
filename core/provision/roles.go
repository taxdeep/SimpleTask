package provision

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	glapi "citus/core/gl/api"
)

// EnsureRoles records the system account roles (gl.account_roles) the
// company lacks: each role points at the account at its default code when
// that account has the role's type; a role marked Create (opening balance
// equity, exchange gain or loss) gets its account created first, at the
// default code or the next free one. Roles already recorded are left alone,
// so an admin's reassignment survives. The caller has set app.company_id.
func EnsureRoles(ctx context.Context, tx Execer, companyID string) error {
	var base string
	if err := tx.QueryRowContext(ctx, `SELECT base_currency FROM tenancy.companies WHERE id = $1`, companyID).Scan(&base); err != nil {
		return fmt.Errorf("provision: base currency: %w", err)
	}
	if base == "" {
		base = "CAD"
	}
	for _, spec := range glapi.Roles {
		var have bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM gl.account_roles WHERE company_id = $1 AND role = $2)`,
			companyID, string(spec.Role)).Scan(&have); err != nil {
			return fmt.Errorf("provision: role %s: %w", spec.Role, err)
		}
		if have {
			continue
		}
		id, err := roleAccount(ctx, tx, companyID, base, spec)
		if err != nil {
			return err
		}
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.account_roles (company_id, role, account_id)
			VALUES ($1, $2, $3::uuid) ON CONFLICT DO NOTHING`, companyID, string(spec.Role), id); err != nil {
			return fmt.Errorf("provision: role %s: %w", spec.Role, err)
		}
	}
	return nil
}

// roleAccount finds (or, for a Create role, makes) the account for a role:
// the default code when it holds an account of the role's type, else for a
// Create role the next code up to +9 that is free (created there) or holds
// the role's own account from an earlier run. "" means none (the role stays
// unrecorded and RoleCode falls back to the default code).
func roleAccount(ctx context.Context, tx Execer, companyID, base string, spec glapi.RoleSpec) (string, error) {
	start, _ := strconv.Atoi(spec.DefaultCode)
	for c := start; c < start+10; c++ {
		code := strconv.Itoa(c)
		var id, typ, name string
		var bankAcct bool
		err := tx.QueryRowContext(ctx, `
			SELECT id::text, type::text, name, COALESCE(control_module, '') = 'bank' FROM gl.accounts
			WHERE company_id = $1 AND code = $2`, companyID, code).Scan(&id, &typ, &name, &bankAcct)
		if errors.Is(err, sql.ErrNoRows) {
			if !spec.Create {
				return "", nil
			}
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
				VALUES ($1, $2, $3, $4::gl_account_type, $5, TRUE)
				RETURNING id::text`, companyID, code, spec.DefaultName, string(spec.Type), base).Scan(&id); err != nil {
				return "", fmt.Errorf("provision: account %s: %w", code, err)
			}
			return id, nil
		}
		if err != nil {
			return "", err
		}
		// A bank account (auto-coded 1010–1099) is never a role's plain
		// account: the code is taken, try the next.
		if !bankAcct && typ == string(spec.Type) && (c == start || name == spec.DefaultName) {
			return id, nil
		}
		if !spec.Create {
			return "", nil
		}
	}
	return "", nil
}

// EnsureAllRoles runs EnsureRoles for every active company, each in its own
// company-scoped transaction; errors are returned joined.
func EnsureAllRoles(ctx context.Context, pool *sql.DB) error {
	ids, err := activeCompanies(ctx, pool)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := inCompany(ctx, pool, id, func(tx *sql.Tx) error { return EnsureRoles(ctx, tx, id) }); err != nil {
			errs = append(errs, fmt.Errorf("company %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}
