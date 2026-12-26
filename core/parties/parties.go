// Package parties owns the customers (AR) and vendors (AP) a company does
// business with. It is the single source of truth referenced by
// ar.invoices.contact_id and ap.bills.vendor_id.
//
// A party carries a type tag:
//   - "customer"  — sells goods/services to us, bills us (AR)
//   - "vendor"    — buys from us, pays us (AP)
//   - "both"      — the same organisation on both sides
//
// Because a customer can also be a vendor, AR and AP both read from one table.
package parties

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"citus/core/engineapi"
	partiesmig "citus/core/parties/migrations"
	"citus/core/platform"
)

// ErrNotFound is returned when a party does not exist in this company.
var ErrNotFound = errors.New("parties: not found")

// ErrInvalidType is returned for an unknown party type.
var ErrInvalidType = errors.New("parties: invalid type")

// ErrNameConflict is returned when re-activating a party whose name is now
// used by another active party.
var ErrNameConflict = errors.New("parties: an active party with this name already exists")

// ErrVersionConflict is returned when somebody else changed the party since
// the edit was opened.
var ErrVersionConflict = errors.New("parties: this party was changed by someone else; reload it")

// InvalidError is a field that fails validation.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return "parties: " + e.Msg }

// Valid party types.
const (
	TypeCustomer = "customer"
	TypeVendor   = "vendor"
	TypeBoth     = "both"
)

// IsValidType reports whether t is a known party type.
func IsValidType(t string) bool {
	return t == TypeCustomer || t == TypeVendor || t == TypeBoth
}

// Module returns the parties functional module.
func Module() engineapi.Module { return partiesModule{} }

type partiesModule struct{}

func (partiesModule) Name() string { return "parties" }

func (partiesModule) Migrations() fs.FS { return partiesmig.FS }

func (partiesModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "parties.read", Description: "Read customers and vendors"},
		{Key: "parties.write", Description: "Create or edit customers and vendors"},
	}
}

func (partiesModule) Register(reg engineapi.Registrar) error {
	_ = reg
	return nil
}

// Party is one business contact.
type Party struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	TaxRegNo string `json:"tax_reg_no"`
	Currency string `json:"currency"`
	IsActive bool   `json:"is_active"`
	Notes    string `json:"notes"`
	// Business line fields (BL-00 §8). Nil terms = use the line's default
	// terms; nil credit limit = no limit.
	ContactName      string  `json:"contact_name"`
	PaymentTermsDays *int    `json:"payment_terms_days"`
	CreditLimit      *string `json:"credit_limit"`
	ShippingAddress  string  `json:"shipping_address"`
	DefaultAccount   string  `json:"default_account"`
	DefaultTaxCode   string  `json:"default_tax_code"`
	// Version changes with every edit; send it back with one.
	Version int64 `json:"version"`
}

// Field is an optional input field. Set is false when the request did not
// mention the field (an update then keeps the stored value); Value is nil
// for an explicit null.
type Field[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON marks the field as set.
func (f *Field[T]) UnmarshalJSON(b []byte) error {
	f.Set = true
	if string(b) == "null" {
		f.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	f.Value = &v
	return nil
}

// Of returns a set field holding v.
func Of[T any](v T) Field[T] { return Field[T]{Set: true, Value: &v} }

// PartyInput is the wire input for creating or editing a party. The
// original fields are always written; the business line fields only when
// Set, so existing callers that do not send them keep the stored values.
type PartyInput struct {
	Type     string
	Name     string
	Email    string
	Phone    string
	Address  string
	TaxRegNo string
	Currency string
	Notes    string

	ContactName      Field[string]
	PaymentTermsDays Field[int]
	CreditLimit      Field[json.Number]
	ShippingAddress  Field[string]
	DefaultAccount   Field[string]
	DefaultTaxCode   Field[string]

	// Version is the one an edit started from; 0 does not check.
	Version int64
}

// extra lists the set business line fields as column = value pairs.
func (in PartyInput) extra() ([]string, []any, error) {
	var cols []string
	var vals []any
	str := func(col string, f Field[string], max int) error {
		if !f.Set {
			return nil
		}
		v := ""
		if f.Value != nil {
			v = strings.TrimSpace(*f.Value)
		}
		if utf8.RuneCountInString(v) > max {
			return &InvalidError{Msg: fmt.Sprintf("%s longer than %d characters", col, max)}
		}
		cols, vals = append(cols, col), append(vals, v)
		return nil
	}
	if err := str("contact_name", in.ContactName, 80); err != nil {
		return nil, nil, err
	}
	if err := str("shipping_address", in.ShippingAddress, 300); err != nil {
		return nil, nil, err
	}
	if err := str("default_account", in.DefaultAccount, 40); err != nil {
		return nil, nil, err
	}
	if err := str("default_tax_code", in.DefaultTaxCode, 80); err != nil {
		return nil, nil, err
	}
	if in.PaymentTermsDays.Set {
		var v any
		if p := in.PaymentTermsDays.Value; p != nil {
			if *p < 0 || *p > 365 {
				return nil, nil, &InvalidError{Msg: "payment_terms_days must be 0-365"}
			}
			v = *p
		}
		cols, vals = append(cols, "payment_terms_days"), append(vals, v)
	}
	if in.CreditLimit.Set {
		var v any
		if p := in.CreditLimit.Value; p != nil && *p != "" {
			m, ok := platform.NewMoneyFromString(string(*p))
			if !ok || m.Cmp(platform.ZeroMoney()) < 0 {
				return nil, nil, &InvalidError{Msg: "credit_limit must be a non-negative amount"}
			}
			v = m.String()
		}
		cols, vals = append(cols, "credit_limit"), append(vals, v)
	}
	return cols, vals, nil
}

// partyCols is the SELECT list matching scanParty.
const partyCols = `id::text, party_type, name, email, phone, address, tax_reg_no,
	currency, is_active, notes, contact_name, payment_terms_days, credit_limit::text,
	shipping_address, default_account, default_tax_code, version`

type scanner interface{ Scan(dest ...any) error }

func scanParty(r scanner) (Party, error) {
	var p Party
	var terms sql.NullInt64
	var limit sql.NullString
	if err := r.Scan(&p.ID, &p.Type, &p.Name, &p.Email, &p.Phone, &p.Address, &p.TaxRegNo,
		&p.Currency, &p.IsActive, &p.Notes, &p.ContactName, &terms, &limit,
		&p.ShippingAddress, &p.DefaultAccount, &p.DefaultTaxCode, &p.Version); err != nil {
		return Party{}, err
	}
	if terms.Valid {
		n := int(terms.Int64)
		p.PaymentTermsDays = &n
	}
	if limit.Valid {
		p.CreditLimit = &limit.String
	}
	return p, nil
}

// Service implements party operations.
type Service struct{}

// NewService constructs the parties service.
func NewService() *Service { return &Service{} }

// List returns all active parties of the kind. kind is "customer", "vendor"
// or "all". A party of type "both" matches both customer and vendor kinds.
func (s *Service) List(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, kind string) ([]Party, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+partyCols+`
		FROM parties.parties
		WHERE company_id = $1 AND is_active = TRUE`+kindFilter(kind)+`
		ORDER BY name`, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Party, 0)
	for rows.Next() {
		p, err := scanParty(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func kindFilter(kind string) string {
	switch kind {
	case "customer":
		return ` AND party_type IN ('customer','both')`
	case "vendor":
		return ` AND party_type IN ('vendor','both')`
	}
	return ""
}

// ListOptions filters and pages the party list (BL-01 §2.8).
type ListOptions struct {
	Kind   string // customer | vendor | all
	Q      string // matches name, email, phone, contact name
	Status string // active (default) | inactive | all
	Sort   string // name (default) | -name
	Offset int
	Limit  int
}

// Page is the paged party list.
type Page struct {
	Items        []Party        `json:"items"`
	NextCursor   *string        `json:"next_cursor"`
	TotalCount   int            `json:"total_count"`
	StatusCounts map[string]int `json:"status_counts"`
}

// EncodeCursor / DecodeCursor make the opaque page cursor (an offset).
func EncodeCursor(off int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(off)))
}

// DecodeCursor reads a cursor made by EncodeCursor.
func DecodeCursor(c string) (int, bool) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || !strings.HasPrefix(string(b), "o:") {
		return 0, false
	}
	n, err := strconv.Atoi(string(b[2:]))
	return n, err == nil && n >= 0
}

// ListPage returns one page of parties, inactive ones included on request,
// with the counts of active / inactive parties matching the other filters.
func (s *Service) ListPage(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, o ListOptions) (Page, error) {
	base := `company_id = $1` + kindFilter(o.Kind)
	args := []any{string(companyID)}
	if q := strings.TrimSpace(o.Q); q != "" {
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)+"%")
		base += ` AND (name ILIKE $2 OR email ILIKE $2 OR phone ILIKE $2 OR contact_name ILIKE $2)`
	}
	where := base
	switch o.Status {
	case "", "active":
		where += ` AND is_active`
	case "inactive":
		where += ` AND NOT is_active`
	case "all":
	default:
		return Page{}, &InvalidError{Msg: "unknown status " + o.Status}
	}
	order := `lower(name), id`
	switch o.Sort {
	case "", "name", "party":
	case "-name", "-party":
		order = `lower(name) DESC, id DESC`
	default:
		return Page{}, &InvalidError{Msg: "unknown sort " + o.Sort}
	}
	if o.Limit <= 0 {
		o.Limit = 100
	}
	page := Page{Items: make([]Party, 0)}
	n := len(args)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM parties.parties WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		partyCols, where, order, n+1, n+2), append(append([]any(nil), args...), o.Limit+1, o.Offset)...)
	if err != nil {
		return Page{}, err
	}
	for rows.Next() {
		p, err := scanParty(rows)
		if err != nil {
			rows.Close()
			return Page{}, err
		}
		page.Items = append(page.Items, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	if len(page.Items) > o.Limit {
		page.Items = page.Items[:o.Limit]
		c := EncodeCursor(o.Offset + o.Limit)
		page.NextCursor = &c
	}
	var active, inactive int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE is_active), count(*) FILTER (WHERE NOT is_active)
		FROM parties.parties WHERE `+base, args...).Scan(&active, &inactive); err != nil {
		return Page{}, err
	}
	page.StatusCounts = map[string]int{"active": active, "inactive": inactive, "all": active + inactive}
	switch o.Status {
	case "", "active":
		page.TotalCount = active
	case "inactive":
		page.TotalCount = inactive
	default:
		page.TotalCount = active + inactive
	}
	return page, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Get returns one party, active or not.
func (s *Service) Get(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string) (Party, error) {
	if !uuidRe.MatchString(partyID) {
		return Party{}, ErrNotFound
	}
	p, err := scanParty(tx.QueryRowContext(ctx, `SELECT `+partyCols+`
		FROM parties.parties WHERE id = $2::uuid AND company_id = $1`, string(companyID), partyID))
	if errors.Is(err, sql.ErrNoRows) {
		return Party{}, ErrNotFound
	}
	return p, err
}

// Activate re-activates a deactivated party.
func (s *Service) Activate(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string) (Party, error) {
	if !uuidRe.MatchString(partyID) {
		return Party{}, ErrNotFound
	}
	p, err := scanParty(tx.QueryRowContext(ctx, `
		UPDATE parties.parties
		SET is_active = TRUE, updated_at = now(),
		    version = version + CASE WHEN is_active THEN 0 ELSE 1 END
		WHERE id = $2::uuid AND company_id = $1
		RETURNING `+partyCols, string(companyID), partyID))
	if errors.Is(err, sql.ErrNoRows) {
		return Party{}, ErrNotFound
	}
	if nameTaken(err) {
		return Party{}, ErrNameConflict
	}
	return p, err
}

// Create inserts a new party and returns it.
func (s *Service) Create(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, in PartyInput) (Party, error) {
	if !IsValidType(in.Type) {
		return Party{}, ErrInvalidType
	}
	if in.Name == "" {
		return Party{}, errors.New("parties: name required")
	}
	if in.Currency == "" {
		in.Currency = "CAD"
	}
	cols, vals, err := in.extra()
	if err != nil {
		return Party{}, err
	}
	colSQL, valSQL := "", ""
	args := []any{string(companyID), in.Type, in.Name, in.Email, in.Phone, in.Address,
		in.TaxRegNo, in.Currency, in.Notes, string(tx.UserID())}
	for i, c := range cols {
		args = append(args, vals[i])
		colSQL += ", " + c
		valSQL += fmt.Sprintf(", $%d", len(args))
	}
	p, err := scanParty(tx.QueryRowContext(ctx, `
		INSERT INTO parties.parties (company_id, party_type, name, email, phone,
		  address, tax_reg_no, currency, notes, created_by`+colSQL+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid`+valSQL+`)
		RETURNING `+partyCols, args...))
	if nameTaken(err) {
		return Party{}, ErrNameConflict
	}
	return p, err
}

// nameTaken: another active party has this name.
func nameTaken(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "ux_parties_company_name"
}

// Update edits an existing party and returns it. A blank type keeps the
// party's; a Version other than the party's is refused.
func (s *Service) Update(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string, in PartyInput) (Party, error) {
	if in.Type != "" && !IsValidType(in.Type) {
		return Party{}, ErrInvalidType
	}
	if in.Name == "" {
		return Party{}, errors.New("parties: name required")
	}
	if in.Currency == "" {
		in.Currency = "CAD"
	}
	if !uuidRe.MatchString(partyID) {
		return Party{}, ErrNotFound
	}
	cols, vals, err := in.extra()
	if err != nil {
		return Party{}, err
	}
	var version int64
	err = tx.QueryRowContext(ctx, `SELECT version FROM parties.parties
		WHERE id = $2::uuid AND company_id = $1 FOR UPDATE`, string(companyID), partyID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return Party{}, ErrNotFound
	}
	if err != nil {
		return Party{}, err
	}
	if in.Version != 0 && in.Version != version {
		return Party{}, ErrVersionConflict
	}
	args := []any{string(companyID), partyID, in.Type, in.Name, in.Email, in.Phone,
		in.Address, in.TaxRegNo, in.Currency, in.Notes}
	set := ""
	for i, c := range cols {
		args = append(args, vals[i])
		set += fmt.Sprintf(", %s = $%d", c, len(args))
	}
	p, err := scanParty(tx.QueryRowContext(ctx, `
		UPDATE parties.parties
		SET party_type = COALESCE(NULLIF($3, ''), party_type), name = $4, email = $5, phone = $6, address = $7,
		    tax_reg_no = $8, currency = $9, notes = $10`+set+`,
		    updated_at = now(), version = version + 1
		WHERE id = $2::uuid AND company_id = $1
		RETURNING `+partyCols, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Party{}, ErrNotFound
	}
	if nameTaken(err) {
		return Party{}, ErrNameConflict
	}
	if err != nil {
		return Party{}, err
	}
	return p, nil
}

// Deactivate soft-deletes a party (keeps the history for existing documents).
func (s *Service) Deactivate(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string) error {
	if !uuidRe.MatchString(partyID) {
		return ErrNotFound
	}
	tag, err := tx.ExecContext(ctx, `
		UPDATE parties.parties
		SET is_active = FALSE, updated_at = now(), version = version + 1
		WHERE id = $2::uuid AND company_id = $1`, string(companyID), partyID)
	if err != nil {
		return err
	}
	n, _ := tag.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
