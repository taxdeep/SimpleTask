package http

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"citus/core/identity"
	"citus/core/platform"
	"citus/core/tenancy"
)

// Role ranks, lowest to highest. A route requires a minimum rank; a user's
// rank in a company is their highest role there. A sysadmin outranks every
// company role (docs/users-and-roles.md §2.1: a sysadmin administers any
// company without being a member).
const (
	rankNone = iota
	rankViewer
	rankAccountant
	rankAdmin
	rankOwner
	rankSysadmin
)

var roleRanks = map[string]int{
	tenancy.RoleViewer:     rankViewer,
	tenancy.RoleAccountant: rankAccountant,
	tenancy.RoleAdmin:      rankAdmin,
	tenancy.RoleOwner:      rankOwner,
}

var rankNames = map[int]string{
	rankViewer:     tenancy.RoleViewer,
	rankAccountant: tenancy.RoleAccountant,
	rankAdmin:      tenancy.RoleAdmin,
	rankOwner:      tenancy.RoleOwner,
}

// requiredRank is the authorization policy for company routes, keyed on the
// method and the path below /api/c/{companyID}/. It follows the role table in
// docs/users-and-roles.md §2:
//
//	viewer     — read anything (every GET)
//	accountant — record transactions: journal entries, AR, AP, bank, parties
//	admin      — configuration and period control: chart of accounts, tax
//	             codes and returns (filing, payment), periods (status, month/year-end close, opening a
//	             year), fiscal year start, members, document numbering,
//	             AR/AP settings; and payroll, reads
//	             included, because pay amounts are confidential
//
// Writes not listed fall to accountant, so a new module's write routes are
// never open to viewers by accident.
func requiredRank(method, sub string) int {
	if hasSegPrefix(sub, "payroll") {
		return rankAdmin
	}
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return rankViewer
	}
	switch {
	case sub == "tax/calculate":
		// A pure computation (the tax a draft line would carry) that writes
		// nothing: anyone who may see documents may preview it.
		return rankViewer
	case sub == "language":
		// The UI language is a display preference stored on the company;
		// any member may switch it.
		return rankViewer
	case hasSegPrefix(sub, "cheques/books"), // the next cheque number of an account
		method == http.MethodDelete && hasSegPrefix(sub, "cheques"): // giving a void number free again
		return rankAdmin
	case sub == "fiscal-year-start",
		sub == "profile",
		sub == "numbering", // prefixes and next numbers of documents
		sub == "ar/settings", sub == "ap/settings",
		sub == "ai", // turning it on sends data to an outside service
		hasSegPrefix(sub, "members"),
		hasSegPrefix(sub, "gl/periods"),
		hasSegPrefix(sub, "gl/accounts"),
		hasSegPrefix(sub, "gl/account-roles"),
		hasSegPrefix(sub, "tax"),
		hasSegPrefix(sub, "fx"): // fetching rates is configuration; reads are viewer
		return rankAdmin
	default:
		return rankAccountant
	}
}

// hasSegPrefix reports whether path starts with prefix on a segment boundary
// ("tax" matches "tax" and "tax/codes", not "taxonomy").
func hasSegPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// CompanyGuard authenticates and authorizes every request under
// /api/c/{companyID}/ before it reaches a module handler. Mount it on the
// root router (r.Use) BEFORE any route is registered, so every current and
// future company route is covered without each module having to remember:
//
//  1. a valid session (401 auth.required otherwise; 503 server.unavailable
//     when that cannot be told);
//  2. membership of that company, or sysadmin (403 company.forbidden);
//  3. the role the route needs (403 auth.insufficient_role).
//
// On success the acting user is put in the request context, which InTx
// stamps as app.user_id — so posted_by / created_by come from the session,
// never from a client-supplied header.
//
// Requests outside /api/c/ pass through untouched (login, /api/me, setup and
// /api/admin do their own checks).
func (s *Server) CompanyGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rest, ok := strings.CutPrefix(req.URL.Path, "/api/c/")
		if !ok {
			next.ServeHTTP(w, req)
			return
		}
		rawID, sub, _ := strings.Cut(rest, "/")
		if !isUUID(rawID) {
			// Also keeps malformed ids from reaching SQL as raw errors.
			writeErr(w, http.StatusNotFound, "company.not_found", "unknown company")
			return
		}
		companyID := platform.CompanyID(rawID)

		uid, err := s.currentUser(req)
		if err != nil {
			writeAuthErr(w, err)
			return
		}

		rank := rankNone
		err = s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
			is, err := s.identity.IsSysadmin(req.Context(), tx, uid)
			if err != nil {
				return err
			}
			if is {
				rank = rankSysadmin
				return nil
			}
			roles, err := s.tenancy.CheckAccess(req.Context(), tx, uid, companyID)
			if err != nil {
				return err
			}
			for _, r := range roles {
				rank = max(rank, roleRanks[r])
			}
			return nil
		})
		switch {
		case errors.Is(err, tenancy.ErrForbidden) || (err == nil && rank == rankNone):
			writeErr(w, http.StatusForbidden, "company.forbidden", "not a member of this company")
			return
		case err != nil:
			writeAuthErr(w, err)
			return
		}

		if need := requiredRank(req.Method, sub); rank < need {
			writeErr(w, http.StatusForbidden, "auth.insufficient_role",
				"this action requires the "+rankNames[need]+" role or higher")
			return
		}

		ctx := platform.ContextWithUserID(req.Context(), uid)
		ctx = platform.ContextWithCompanyID(ctx, companyID)
		ctx = platform.ContextAsPerson(ctx, rolesUpTo(rank)...)
		next.ServeHTTP(w, req.WithContext(ctx))
	})
}

// writeAuthErr answers a request whose session could not be confirmed. Only a
// session that does not exist (any more) is 401, which makes the browser ask
// for a login: a database that does not answer is no reason to throw people out.
func writeAuthErr(w http.ResponseWriter, err error) {
	if errors.Is(err, identity.ErrNotFound) {
		writeErr(w, http.StatusUnauthorized, "auth.required", "login required")
		return
	}
	log.Printf("check session: %v", err)
	writeErr(w, http.StatusServiceUnavailable, "server.unavailable", "the server cannot answer right now")
}

// rolesUpTo lists the company roles a rank includes.
func rolesUpTo(rank int) (roles []string) {
	for r, name := range rankNames {
		if r <= rank {
			roles = append(roles, name)
		}
	}
	return roles
}

// isUUID reports whether s is a canonical 8-4-4-4-12 hex UUID.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}
