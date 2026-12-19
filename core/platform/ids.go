package platform

import "time"

// Typed identifiers. They are distinct named types so a CompanyID can never be
// accidentally passed where a UserID is expected, and company scoping cannot be
// dropped by a careless refactor.

// CompanyID identifies an accounting entity (one set of books).
type CompanyID string

// UserID identifies a global login account.
type UserID string

// OrgID identifies a tenant / billing unit.
type OrgID string

// Date is a calendar date without a time zone (ADR 2.3: "记账日期是不带时区的
// DATE"). It is deliberately a value type over an int64 day number rather than
// time.Time, because time.Time carries a location and would let a time zone
// shift a posting date by a day. Rendering and parsing are the caller's job.
type Date string

// NewDate formats an instant into a posting date, in the instant's OWN
// location. The time must already be placed in the location the user intended;
// this function performs no conversion of its own.
//
// It must not call t.UTC(): converting first would shift the calendar day for
// any instant near midnight (2026-12-16 20:00 in UTC-5 is already 2026-12-17
// in UTC), silently moving a posting into a different period. Formatting with
// the existing location keeps the date the user picked.
func NewDate(t time.Time) Date { return Date(t.Format("2006-01-02")) }

// Company is the identity of the tenant being served by the current request.
// It is resolved by HTTP middleware and read back through Tx.CompanyID().
// Functional modules never receive companyID as a function argument
// (ADR 4.3: "公司 ID 不出现在请求结构里").
type CompanyIDCtxKey struct{}

// UserIDCtxKey carries the acting user into context.
type UserIDCtxKey struct{}