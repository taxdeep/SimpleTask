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
	"errors"
	"io/fs"

	"simpletask/accounting/internal/engine/engineapi"
	"simpletask/accounting/internal/engine/platform"
	partiesmig "simpletask/accounting/internal/modules/parties/migrations"
)

// ErrNotFound is returned when a party does not exist in this company.
var ErrNotFound = errors.New("parties: not found")

// ErrInvalidType is returned for an unknown party type.
var ErrInvalidType = errors.New("parties: invalid type")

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
}

// PartyInput is the wire input for creating or editing a party.
type PartyInput struct {
	Type     string
	Name     string
	Email    string
	Phone    string
	Address  string
	TaxRegNo string
	Currency string
	Notes    string
}

// Service implements party operations.
type Service struct{}

// NewService constructs the parties service.
func NewService() *Service { return &Service{} }

// List returns all active parties of the kind. kind is "customer", "vendor"
// or "all". A party of type "both" matches both customer and vendor kinds.
func (s *Service) List(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, kind string) ([]Party, error) {
	var where string
	switch kind {
	case "customer":
		where = `AND party_type IN ('customer','both')`
	case "vendor":
		where = `AND party_type IN ('vendor','both')`
	default:
		where = ""
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id::text, party_type, name, email, phone, address, tax_reg_no,
		       currency, is_active, notes
		FROM parties.parties
		WHERE company_id = $1 AND is_active = TRUE `+where+`
		ORDER BY name`, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Party, 0)
	for rows.Next() {
		var p Party
		if err := rows.Scan(&p.ID, &p.Type, &p.Name, &p.Email, &p.Phone,
			&p.Address, &p.TaxRegNo, &p.Currency, &p.IsActive, &p.Notes); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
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
	var p Party
	err := tx.QueryRowContext(ctx, `
		INSERT INTO parties.parties (company_id, party_type, name, email, phone,
		  address, tax_reg_no, currency, notes, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid)
		RETURNING id::text, party_type, name, email, phone, address, tax_reg_no,
		        currency, is_active, notes`,
		string(companyID), in.Type, in.Name, in.Email, in.Phone, in.Address,
		in.TaxRegNo, in.Currency, in.Notes, string(tx.UserID())).
		Scan(&p.ID, &p.Type, &p.Name, &p.Email, &p.Phone, &p.Address,
			&p.TaxRegNo, &p.Currency, &p.IsActive, &p.Notes)
	if err != nil {
		return Party{}, err
	}
	return p, nil
}

// Update edits an existing party and returns it.
func (s *Service) Update(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string, in PartyInput) (Party, error) {
	if !IsValidType(in.Type) {
		return Party{}, ErrInvalidType
	}
	if in.Name == "" {
		return Party{}, errors.New("parties: name required")
	}
	if in.Currency == "" {
		in.Currency = "CAD"
	}
	var p Party
	err := tx.QueryRowContext(ctx, `
		UPDATE parties.parties
		SET party_type = $3, name = $4, email = $5, phone = $6, address = $7,
		    tax_reg_no = $8, currency = $9, notes = $10,
		    updated_at = now(), version = version + 1
		WHERE id = $2::uuid AND company_id = $1
		RETURNING id::text, party_type, name, email, phone, address, tax_reg_no,
		        currency, is_active, notes`,
		string(companyID), partyID, in.Type, in.Name, in.Email, in.Phone,
		in.Address, in.TaxRegNo, in.Currency, in.Notes).
		Scan(&p.ID, &p.Type, &p.Name, &p.Email, &p.Phone, &p.Address,
			&p.TaxRegNo, &p.Currency, &p.IsActive, &p.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		return Party{}, ErrNotFound
	}
	if err != nil {
		return Party{}, err
	}
	return p, nil
}

// Deactivate soft-deletes a party (keeps the history for existing documents).
func (s *Service) Deactivate(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, partyID string) error {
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
