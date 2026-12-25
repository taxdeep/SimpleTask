package books

import (
	"context"
	"strings"

	"citus/core/contracts"
	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/bizdoc"
)

// Vendors implements contracts.Bills.
func (s *Service) Vendors(ctx context.Context, tx platform.Tx) ([]contracts.Vendor, error) {
	return query(ctx, tx, "vendors", func(scan func(...any) error) (v contracts.Vendor, err error) {
		err = scan(&v.ID, &v.Name, &v.TaxRegNo, &v.Email, &v.Currency, &v.Terms, &v.Account, &v.TaxCode)
		return v, err
	}, `
		SELECT id::text, name, tax_reg_no, email, currency, payment_terms_days, default_account, default_tax_code
		FROM parties.parties WHERE company_id = $1::uuid AND is_active AND party_type IN ('vendor', 'both')
		ORDER BY lower(name), id`, string(tx.CompanyID()))
}

// Billed implements contracts.Bills.
func (s *Service) Billed(ctx context.Context, tx platform.Tx, vendorID string) ([]contracts.BilledLine, error) {
	return query(ctx, tx, "earlier bills", func(scan func(...any) error) (l contracts.BilledLine, err error) {
		err = scan(&l.BillID, &l.Description, &l.Account, &l.TaxCode)
		return l, err
	}, `
		WITH b AS (SELECT id, bill_date, created_at FROM ap.bills
			WHERE company_id = $1::uuid AND vendor_id = $2::uuid AND status NOT IN ('draft', 'void')
			ORDER BY bill_date DESC, created_at DESC LIMIT 5)
		SELECT b.id::text, l.description, l.account_code, COALESCE(l.tax_code_id, '')
		FROM b JOIN ap.bill_lines l ON l.bill_id = b.id
		ORDER BY b.bill_date DESC, b.created_at DESC, l.id`, string(tx.CompanyID()), vendorID)
}

// similarDays is how far apart two bills of the same total are still worth a
// question. A month apart they are most likely a subscription.
const similarDays = 7

// SimilarBills implements contracts.Bills.
func (s *Service) SimilarBills(ctx context.Context, tx platform.Tx, b contracts.BillPosting, total platform.Money) ([]contracts.SimilarBill, error) {
	q := `SELECT id::text, bill_no, vendor_ref, bill_date::text, total::text, same FROM (
		SELECT *, $3::text <> '' AND $3::text IN (regexp_replace(lower(vendor_ref), '\s', '', 'g'), lower(bill_no)) AS same FROM ap.bills
		WHERE company_id = $1::uuid AND vendor_id = $2::uuid AND status NOT IN ('draft', 'void')) d
		WHERE same OR (currency = $4 AND total = $5::numeric AND abs(bill_date - $6::date) <= $7 AND ($3::text = '' OR vendor_ref = ''))
		ORDER BY same DESC, bill_date DESC, bill_no LIMIT 5`
	if b.Credit {
		q = strings.NewReplacer("bill_no", "credit_no", "ap.bills", "ap.credits", "bill_date", "issue_date").Replace(q)
	}
	ref := strings.ToLower(strings.Join(strings.Fields(b.Ref), ""))
	return query(ctx, tx, "similar bills", func(scan func(...any) error) (x contracts.SimilarBill, err error) {
		var amount string
		err = scan(&x.ID, &x.Number, &x.Ref, &x.Date, &amount, &x.SameRef)
		x.Total = money(amount)
		return x, err
	}, q, string(tx.CompanyID()), b.VendorID, ref, b.Currency, total.String(), string(b.Date), similarDays)
}

// BaseCurrency implements contracts.Bills.
func (s *Service) BaseCurrency(ctx context.Context, tx platform.Tx) (string, error) {
	return glapi.BaseCurrency(ctx, tx)
}

func badBill(code, msg string) error { return &bizdoc.InputError{Code: code, Msg: msg} }

// billInput reads the texts of a bill. An amount that is not a number is
// refused, never taken for zero.
func billInput(b contracts.BillPosting) (ap.BillInput, error) {
	in := ap.BillInput{BillNo: strings.TrimSpace(b.Number), ContinueNumbering: b.GoOn, VendorID: b.VendorID, Currency: b.Currency,
		BillDate: b.Date, DueDate: b.Due, VendorRef: strings.TrimSpace(b.Ref), Memo: strings.TrimSpace(b.Memo)}
	rate, err := bizdoc.ParseRate(b.Rate)
	if err != nil {
		return in, err
	}
	in.Rate = rate
	for _, l := range b.Lines {
		if strings.TrimSpace(l.Qty) == "" {
			l.Qty = "1"
		}
		qty, ok := platform.NewMoneyFromString(strings.TrimSpace(l.Qty))
		price, ok2 := platform.NewMoneyFromString(strings.TrimSpace(l.UnitPrice))
		if !ok || !ok2 {
			return in, badBill("bad_amount", "not a number: "+l.Qty+" × "+l.UnitPrice)
		}
		in.Lines = append(in.Lines, ap.BillLineInput{AccountCode: l.Account, Description: strings.TrimSpace(l.Description),
			Qty: qty, UnitPrice: price, TaxCodeID: l.TaxCode})
	}
	for _, x := range b.Taxes {
		m, ok := platform.NewMoneyFromString(strings.TrimSpace(x.Amount))
		if !ok {
			return in, &contracts.TaxError{Code: "tax.bad_override", Msg: "tax amount " + x.Amount + " is not a number"}
		}
		in.TaxOverrides = append(in.TaxOverrides, ap.TaxOverride{Code: strings.TrimSpace(x.Code), Amount: m.RoundToMinorUnits(2)})
	}
	return in, nil
}

// BillTotals implements contracts.Bills.
func (s *Service) BillTotals(ctx context.Context, tx platform.Tx, b contracts.BillPosting) (contracts.BillTotals, error) {
	in, err := billInput(b)
	if err != nil {
		return contracts.BillTotals{}, err
	}
	return s.ap.Totals(ctx, tx, in)
}

// PostBill implements contracts.Bills.
func (s *Service) PostBill(ctx context.Context, tx platform.Tx, b contracts.BillPosting, idemKey string) (contracts.Posted, error) {
	out := contracts.Posted{Kind: contracts.PostedBill}
	in, err := billInput(b)
	if err != nil {
		return out, err
	}
	// The screens' form checks these; here they come from anywhere.
	switch {
	case len(in.Lines) == 0:
		return out, badBill("no_lines", "the bill has no lines")
	case b.VendorID == "":
		return out, badBill("no_vendor", "choose the vendor")
	case b.Currency == "":
		return out, badBill("no_currency", "choose the currency")
	case b.Due != "" && b.Due < b.Date:
		return out, badBill("bad_due", "the due date is before the date of the bill")
	}
	for i, l := range in.Lines {
		if l.AccountCode == "" {
			return out, gl_domain.Refuse("gl.account_required", "line %d has no account", i+1)
		}
	}
	list, err := s.Vendors(ctx, tx)
	if err != nil {
		return out, err
	}
	known := false
	for _, v := range list {
		known = known || v.ID == b.VendorID
	}
	if !known {
		return out, badBill("no_vendor", "the vendor does not exist or is inactive")
	}
	in.IdemKey = idemKey
	if b.Credit {
		out.Kind = contracts.PostedCredit
		c, err := s.ap.PostCredit(ctx, tx, ap.CreditInput{CreditNo: in.BillNo, ContinueNumbering: in.ContinueNumbering, VendorID: in.VendorID,
			Currency: in.Currency, IssueDate: in.BillDate, IdemKey: idemKey, Lines: in.Lines, VendorRef: in.VendorRef, Memo: in.Memo,
			Rate: in.Rate, TaxOverrides: in.TaxOverrides})
		out.ID, out.Number, out.EntryID = c.ID, c.CreditNo, c.GLEntryID
		return out, err
	}
	p, err := s.ap.PostBill(ctx, tx, in)
	if err == nil && p.Total.Cmp(platform.ZeroMoney()) <= 0 {
		err = badBill("bad_amount", "the total of a bill must be above 0")
	}
	out.ID, out.Number, out.EntryID = p.ID, p.BillNo, p.GLEntryID
	return out, err
}

// VoidBill implements contracts.Bills.
func (s *Service) VoidBill(ctx context.Context, tx platform.Tx, p contracts.Posted, reason string) error {
	if p.Kind == contracts.PostedCredit {
		return s.ap.VoidCredit(ctx, tx, p.ID, reason)
	}
	return s.ap.VoidBill(ctx, tx, p.ID, reason)
}

// ActionPostBill is the AI action that posts a bill once a person approved it.
const ActionPostBill = "bill.post"

// Actions are what a language model may ask of the accounting modules
// (docs/ai.md). Each runs a method of this service, like any other caller.
func (s *Service) Actions() []contracts.AIAction {
	return []contracts.AIAction{{
		ID:    ActionPostBill,
		Level: contracts.AIPost,
		Role:  "accountant",
		About: "Post a vendor's bill, or a vendor credit. Amounts are before tax; tax, exchange and the journal entry are worked out by the program.",
		Input: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["vendor_id", "currency", "date", "lines"],
  "properties": {
    "credit": {"type": "boolean", "description": "true for a credit note of the vendor"},
    "number": {"type": "string", "description": "our number; empty for the next one"},
    "continue_numbering": {"type": "boolean"},
    "vendor_id": {"type": "string"},
    "currency": {"type": "string"},
    "date": {"type": "string", "format": "date"},
    "due_date": {"type": "string"},
    "vendor_ref": {"type": "string", "description": "the vendor's own invoice number"},
    "memo": {"type": "string"},
    "exchange_rate": {"type": "string", "description": "empty for the published rate"},
    "lines": {"type": "array", "minItems": 1, "items": {
      "type": "object",
      "additionalProperties": false,
      "required": ["account_code", "unit_price"],
      "properties": {
        "account_code": {"type": "string"},
        "description": {"type": "string"},
        "qty": {"type": "string"},
        "unit_price": {"type": "string"},
        "tax_code_id": {"type": "string"}
      }}},
    "tax_overrides": {"type": "array", "items": {
      "type": "object",
      "additionalProperties": false,
      "required": ["code", "amount"],
      "properties": {"code": {"type": "string"}, "amount": {"type": "string"}}}}
  }
}`,
		Run: func(ctx context.Context, tx platform.Tx, run contracts.AIRun) (contracts.AIOutcome, error) {
			var b contracts.BillPosting
			if err := run.Decode(&b); err != nil {
				return contracts.AIOutcome{}, badBill("bad_input", "the bill cannot be read: "+err.Error())
			}
			p, err := s.PostBill(ctx, tx, b, run.Key)
			return contracts.AIOutcome{Kind: p.Kind, ID: p.ID, Number: p.Number, EntryID: p.EntryID}, err
		},
	}}
}
