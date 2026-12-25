package http

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"citus/core/identity"
	"citus/core/platform"
	"citus/core/provision"
	"citus/core/tenancy"
)

// registerAdmin mounts the user/company administration routes.
//
// Authorisation model (see docs/users-and-roles.md):
//   - sysadmin: any organization. Creates companies and users, assigns roles
//     anywhere.
//   - company owner/admin: manages only their own company's members.
func (s *Server) registerAdmin(r chi.Router) {
	r.Get("/api/admin/users", s.adminListUsers)
	r.Post("/api/admin/users", s.adminCreateUser)
	r.Patch("/api/admin/users/{userID}", s.adminSetUserActive)
	r.Post("/api/admin/companies", s.adminCreateCompany)

	r.Get("/api/c/{companyID}/members", s.listMembers)
	r.Post("/api/c/{companyID}/members", s.addMember)
	r.Patch("/api/c/{companyID}/members/{userID}", s.setMemberRole)
	r.Delete("/api/c/{companyID}/members/{userID}", s.removeMember)
}

// ── helpers ─────────────────────────────────────────────────────────────────

// requireUser resolves the session and returns the user id, writing 401 on
// failure.
func (s *Server) requireUser(w http.ResponseWriter, req *http.Request) (platform.UserID, bool) {
	uid, err := s.currentUser(req)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "auth.required", "login required")
		return "", false
	}
	return uid, true
}

// requireSysadmin ensures the caller is a system administrator.
func (s *Server) requireSysadmin(w http.ResponseWriter, req *http.Request) (platform.UserID, bool) {
	uid, ok := s.requireUser(w, req)
	if !ok {
		return "", false
	}
	var is bool
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		is, err = s.identity.IsSysadmin(req.Context(), tx, uid)
		return err
	})
	if err != nil || !is {
		writeErr(w, http.StatusForbidden, "admin.required", "system administrator required")
		return "", false
	}
	return uid, true
}

// SysadminOnly lets only system administrators through, for the admin routes
// of a module. The user is put in the request context, as CompanyGuard does.
func (s *Server) SysadminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if uid, ok := s.requireSysadmin(w, req); ok {
			next.ServeHTTP(w, req.WithContext(platform.ContextWithUserID(req.Context(), uid)))
		}
	})
}

// requireCompanyAdmin ensures the caller is a sysadmin or an owner/admin of the
// given company.
func (s *Server) requireCompanyAdmin(w http.ResponseWriter, req *http.Request, companyID platform.CompanyID) (platform.UserID, bool) {
	uid, ok := s.requireUser(w, req)
	if !ok {
		return "", false
	}
	var allowed bool
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var is bool
		if err := s.dbIsSysadmin(req, tx, uid, &is); err != nil {
			return err
		}
		if is {
			allowed = true
			return nil
		}
		roles, err := s.tenancy.CheckAccess(req.Context(), tx, uid, companyID)
		if err != nil {
			return err
		}
		for _, role := range roles {
			if role == tenancy.RoleOwner || role == tenancy.RoleAdmin {
				allowed = true
			}
		}
		return nil
	})
	if err != nil || !allowed {
		writeErr(w, http.StatusForbidden, "company.admin_required", "company owner or admin required")
		return "", false
	}
	return uid, true
}

func (s *Server) dbIsSysadmin(req *http.Request, tx platform.Tx, uid platform.UserID, out *bool) error {
	var err error
	*out, err = s.identity.IsSysadmin(req.Context(), tx, uid)
	return err
}

// ── sysadmin: users ─────────────────────────────────────────────────────────

func (s *Server) adminListUsers(w http.ResponseWriter, req *http.Request) {
	if _, ok := s.requireSysadmin(w, req); !ok {
		return
	}
	var users []identity.User
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		users, err = s.identity.ListUsers(req.Context(), tx)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) adminCreateUser(w http.ResponseWriter, req *http.Request) {
	if _, ok := s.requireSysadmin(w, req); !ok {
		return
	}
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		IsSysadmin bool   `json:"is_sysadmin"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var uid platform.UserID
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		uid, err = s.identity.CreateUser(req.Context(), tx, body.Email, body.Password, body.IsSysadmin)
		return err
	})
	switch {
	case err == identity.ErrEmailTaken:
		writeErr(w, http.StatusConflict, "user.email_taken", "该邮箱已被注册")
		return
	case err == identity.ErrWeakPasswordForCreate:
		writeErr(w, http.StatusBadRequest, "user.weak_password", err.Error())
		return
	case err == identity.ErrBadEmail:
		writeErr(w, http.StatusBadRequest, "user.bad_email", err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user_id": string(uid)})
}

func (s *Server) adminSetUserActive(w http.ResponseWriter, req *http.Request) {
	if _, ok := s.requireSysadmin(w, req); !ok {
		return
	}
	target := platform.UserID(chi.URLParam(req, "userID"))
	var body struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		return s.identity.SetActive(req.Context(), tx, target, body.Active)
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ── sysadmin: companies ─────────────────────────────────────────────────────

func (s *Server) adminCreateCompany(w http.ResponseWriter, req *http.Request) {
	uid, ok := s.requireSysadmin(w, req)
	if !ok {
		return
	}
	var body struct {
		Name         string `json:"name"`
		OrgID        string `json:"org_id"`
		BaseCurrency string `json:"base_currency"`
		Locale       string `json:"locale"`
		Language     string `json:"language"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "company.name_required", "公司名称必填")
		return
	}
	var c tenancy.Company
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		orgID := body.OrgID
		if orgID == "" {
			// A sysadmin creating a company without naming an organization
			// uses the organization of a company they already belong to.
			//
			// It must be derived from company_members, not org_members:
			// org_members is protected by an app.org_id RLS policy that hides
			// every row while that variable is unset, so a direct org lookup
			// returns nothing on the company-creation path.
			err := tx.QueryRowContext(req.Context(), `
				SELECT c.org_id::text
				FROM tenancy.companies c
				JOIN tenancy.company_members cm ON cm.company_id = c.id
				WHERE cm.user_id = $1
				ORDER BY c.created_at
				LIMIT 1`, string(uid)).Scan(&orgID)
			if err == sql.ErrNoRows {
				// A sysadmin who belongs to no company yet: fall back to the
				// oldest organization, creating one if the instance has none.
				err = tx.QueryRowContext(req.Context(), `
					SELECT id::text FROM tenancy.organizations
					ORDER BY created_at LIMIT 1`).Scan(&orgID)
				if err == sql.ErrNoRows {
					err = tx.QueryRowContext(req.Context(), `
						INSERT INTO tenancy.organizations (name, plan)
						VALUES ('Default Organization', 'starter')
						RETURNING id::text`).Scan(&orgID)
				}
			}
			if err != nil {
				return err
			}
		}
		var err error
		c, err = s.tenancy.CreateCompany(req.Context(), tx, tenancy.CreateCompanyInput{
			OrgID:        orgID,
			Name:         body.Name,
			BaseCurrency: body.BaseCurrency,
			Locale:       body.Locale,
			Language:     body.Language,
			CreatedBy:    uid,
		})
		if err != nil {
			return err
		}
		// Give the new company a usable set of books (accounts, tax codes,
		// open periods). RLS needs app.company_id set first.
		if _, err := tx.ExecContext(req.Context(),
			`SELECT set_config('app.company_id', $1, true)`, c.ID); err != nil {
			return err
		}
		return provision.Company(req.Context(), tx, c.ID, c.BaseCurrency)
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "company.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// ── company members ─────────────────────────────────────────────────────────

func (s *Server) listMembers(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	if _, ok := s.requireCompanyAdmin(w, req, companyID); !ok {
		return
	}
	var members []tenancy.Member
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		members, err = s.tenancy.Members(req.Context(), tx, companyID)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"members": members,
		"roles":   tenancy.CompanyRoles,
	})
}

func (s *Server) addMember(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	if _, ok := s.requireCompanyAdmin(w, req, companyID); !ok {
		return
	}
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !tenancy.IsValidRole(body.Role) {
		writeErr(w, http.StatusBadRequest, "member.invalid_role", "角色必须是 owner/admin/accountant/viewer")
		return
	}

	// Resolve the email to a user id. The user must already exist: an
	// accounting system never auto-creates accounts on invitation.
	var target platform.UserID
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		rec, err := s.identity.UserByEmail(req.Context(), tx, body.Email)
		if err != nil {
			return err
		}
		target = rec.ID
		return nil
	})
	if err == identity.ErrNotFound {
		writeErr(w, http.StatusNotFound, "member.user_not_found", "该邮箱没有对应用户，请先由管理员创建用户")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	if err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.tenancy.AddMember(req.Context(), tx, companyID, target, body.Role)
	}); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "member.add_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user_id": string(target), "role": body.Role})
}

func (s *Server) setMemberRole(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	if _, ok := s.requireCompanyAdmin(w, req, companyID); !ok {
		return
	}
	target := platform.UserID(chi.URLParam(req, "userID"))
	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !tenancy.IsValidRole(body.Role) {
		writeErr(w, http.StatusBadRequest, "member.invalid_role", "角色必须是 owner/admin/accountant/viewer")
		return
	}
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.tenancy.SetMemberRole(req.Context(), tx, companyID, target, body.Role)
	})
	switch err {
	case nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case tenancy.ErrMemberNotFound:
		writeErr(w, http.StatusNotFound, "member.not_found", "该用户不是本公司成员")
	default:
		writeErr(w, http.StatusUnprocessableEntity, "member.update_failed", err.Error())
	}
}

func (s *Server) removeMember(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	uid, ok := s.requireCompanyAdmin(w, req, companyID)
	if !ok {
		return
	}
	target := platform.UserID(chi.URLParam(req, "userID"))

	// Never let the last owner be removed: that would leave the company
	// unmanageable.
	var isLastOwner bool
	if err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		members, err := s.tenancy.Members(req.Context(), tx, companyID)
		if err != nil {
			return err
		}
		owners := 0
		for _, m := range members {
			if m.Role == tenancy.RoleOwner {
				owners++
			}
		}
		if owners <= 1 {
			for _, m := range members {
				if m.UserID == string(target) && m.Role == tenancy.RoleOwner {
					isLastOwner = true
				}
			}
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if isLastOwner {
		writeErr(w, http.StatusConflict, "member.last_owner", "不能移除公司唯一的 owner")
		return
	}

	if err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.tenancy.RemoveMember(req.Context(), tx, companyID, target)
	}); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "member.remove_failed", err.Error())
		return
	}
	_ = uid
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}