package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"citus/core/platform"
)

// FilingDetails is who the employer is to the CRA and Service Canada: what
// goes on T4 returns and records of employment, and how often it remits.
type FilingDetails struct {
	LegalName      string `json:"legal_name"`
	PayrollAccount string `json:"payroll_account"` // 123456789RP0001
	RemitterType   string `json:"remitter_type"`   // see RemitterTypes
	AddressLine    string `json:"address_line"`
	City           string `json:"city"`
	Region         string `json:"region"`
	PostalCode     string `json:"postal_code"`
	ContactFirst   string `json:"contact_first"`
	ContactLast    string `json:"contact_last"`
	ContactPhone   string `json:"contact_phone"` // ten digits
	ContactExt     string `json:"contact_ext"`
	ContactEmail   string `json:"contact_email"`
	RPPNumber      string `json:"rpp_number"` // T4 box 50
	Version        int64  `json:"version"`    // 0 = never saved
}

// Issue is something wrong with, or worth checking on, a filing. The UI words
// it from Code.
type Issue struct {
	Level  string `json:"level"` // error: blocks the file | warning
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

const (
	levelError   = "error"
	levelWarning = "warning"
)

func hasErrors(is []Issue) bool {
	return slices.ContainsFunc(is, func(i Issue) bool { return i.Level == levelError })
}

// GetFilingDetails returns the saved details, or the company's name alone.
func (s *Service) GetFilingDetails(ctx context.Context, tx platform.Tx) (FilingDetails, error) {
	var d FilingDetails
	err := tx.QueryRowContext(ctx, `
		SELECT legal_name, payroll_account, remitter_type, address_line, city, region, postal_code,
		       contact_first, contact_last, contact_phone, contact_ext, contact_email, rpp_number, version
		FROM payroll.filing_details WHERE company_id = $1`, string(tx.CompanyID())).
		Scan(&d.LegalName, &d.PayrollAccount, &d.RemitterType, &d.AddressLine, &d.City, &d.Region, &d.PostalCode,
			&d.ContactFirst, &d.ContactLast, &d.ContactPhone, &d.ContactExt, &d.ContactEmail, &d.RPPNumber, &d.Version)
	if errors.Is(err, sql.ErrNoRows) {
		d = FilingDetails{RemitterType: remitRegular}
		err = tx.QueryRowContext(ctx, `SELECT name FROM tenancy.companies WHERE id = $1`,
			string(tx.CompanyID())).Scan(&d.LegalName)
	}
	if err != nil {
		return FilingDetails{}, fmt.Errorf("payroll: read filing details: %w", err)
	}
	return d, nil
}

var (
	payrollAccountRE = regexp.MustCompile(`^[0-9]{9}RP[0-9]{4}$`)
	phoneRE          = regexp.MustCompile(`^[0-9]{10}$`)
	extRE            = regexp.MustCompile(`^[0-9]{0,5}$`)
	rppRE            = regexp.MustCompile(`^([0-9]{7})?$`)
	canadianPostalRE = regexp.MustCompile(`^[A-Z][0-9][A-Z][0-9][A-Z][0-9]$`)
)

// CanadianRegions are the province and territory codes of an address.
var CanadianRegions = []string{"AB", "BC", "MB", "NB", "NL", "NS", "NT", "NU", "ON", "PE", "QC", "SK", "YT"}

// compact drops everything but letters and digits: "V6B 1A1" → "V6B1A1".
func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, s)
}

// SaveFilingDetails validates what was filled in and stores it (optimistic
// lock on Version). Blanks are allowed here; a file that needs them is not.
func (s *Service) SaveFilingDetails(ctx context.Context, tx platform.Tx, in FilingDetails) (FilingDetails, error) {
	for _, f := range []*string{&in.LegalName, &in.AddressLine, &in.City, &in.ContactFirst,
		&in.ContactLast, &in.ContactEmail} {
		*f = strings.Join(strings.Fields(*f), " ")
	}
	in.PayrollAccount, in.Region = compact(in.PayrollAccount), compact(in.Region)
	in.PostalCode, in.RPPNumber = compact(in.PostalCode), compact(in.RPPNumber)
	in.ContactPhone, in.ContactExt = compact(in.ContactPhone), compact(in.ContactExt)
	if len(in.ContactPhone) == 11 {
		in.ContactPhone = strings.TrimPrefix(in.ContactPhone, "1")
	}
	switch {
	case in.LegalName == "":
		return in, fail("filing.name_required", "the employer's legal name is required")
	case in.PayrollAccount != "" && !payrollAccountRE.MatchString(in.PayrollAccount):
		return in, fail("filing.bad_account", "the payroll account number looks like 123456789 RP 0001")
	case !slices.Contains(RemitterTypes, in.RemitterType):
		return in, fail("filing.bad_remitter_type", "unknown remitter type %q", in.RemitterType)
	case in.Region != "" && !slices.Contains(CanadianRegions, in.Region):
		return in, fail("filing.bad_region", "the province must be a two-letter code such as BC")
	case in.PostalCode != "" && !canadianPostalRE.MatchString(in.PostalCode):
		return in, fail("filing.bad_postal_code", "the postal code looks like V6B 1A1")
	case in.ContactPhone != "" && !phoneRE.MatchString(in.ContactPhone):
		return in, fail("filing.bad_phone", "the contact phone number needs ten digits")
	case !extRE.MatchString(in.ContactExt):
		return in, fail("filing.bad_ext", "the phone extension is at most five digits")
	case in.ContactEmail != "" && !validEmail(in.ContactEmail):
		return in, fail("filing.bad_email", "invalid email address")
	case !rppRE.MatchString(in.RPPNumber):
		return in, fail("filing.bad_rpp_number", "a pension plan registration number has seven digits")
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.filing_details (company_id, legal_name, payroll_account, remitter_type,
			address_line, city, region, postal_code, contact_first, contact_last, contact_phone,
			contact_ext, contact_email, rpp_number)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (company_id) DO UPDATE SET legal_name = EXCLUDED.legal_name,
			payroll_account = EXCLUDED.payroll_account, remitter_type = EXCLUDED.remitter_type,
			address_line = EXCLUDED.address_line, city = EXCLUDED.city, region = EXCLUDED.region,
			postal_code = EXCLUDED.postal_code, contact_first = EXCLUDED.contact_first,
			contact_last = EXCLUDED.contact_last, contact_phone = EXCLUDED.contact_phone,
			contact_ext = EXCLUDED.contact_ext, contact_email = EXCLUDED.contact_email,
			rpp_number = EXCLUDED.rpp_number, updated_at = now(),
			version = payroll.filing_details.version + 1
		WHERE payroll.filing_details.version = $15`,
		string(tx.CompanyID()), in.LegalName, in.PayrollAccount, in.RemitterType, in.AddressLine,
		in.City, in.Region, in.PostalCode, in.ContactFirst, in.ContactLast, in.ContactPhone,
		in.ContactExt, in.ContactEmail, in.RPPNumber, in.Version)
	if err != nil {
		return in, fmt.Errorf("payroll: save filing details: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return in, fail("filing.version_conflict", "the filing details were changed by someone else; reload and try again")
	}
	return s.GetFilingDetails(ctx, tx)
}

// issues are what is missing for a T4 return or a record of employment.
func (d FilingDetails) issues() []Issue {
	out := []Issue{} // never null in the JSON
	if d.PayrollAccount == "" {
		out = append(out, Issue{Level: levelError, Code: "no_payroll_account"})
	}
	if d.ContactFirst == "" || d.ContactLast == "" || d.ContactPhone == "" {
		out = append(out, Issue{Level: levelError, Code: "no_contact"})
	}
	if d.AddressLine == "" || d.City == "" || d.Region == "" || d.PostalCode == "" {
		out = append(out, Issue{Level: levelError, Code: "no_employer_address"})
	}
	for _, v := range []string{d.LegalName, d.AddressLine, d.City, d.ContactFirst, d.ContactLast} {
		if !latin(v) {
			out = append(out, Issue{Level: levelError, Code: "not_latin", Detail: v})
		}
	}
	return out
}

// latin reports whether a name can be sent: neither agency takes Chinese
// characters, only the Latin alphabet with its French accents.
func latin(s string) bool {
	for _, r := range s {
		if r < ' ' || (r > '~' && r < 0xA0) || (r > 0xFF && r != 'Œ' && r != 'œ' && r != 'Ÿ' && r != '’') {
			return false
		}
	}
	return true
}

// clip shortens a value to what a field of the file holds.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return strings.TrimSpace(string(r))
}
