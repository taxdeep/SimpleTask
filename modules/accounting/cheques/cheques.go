// Package cheques is the register of cheque numbers (numbering plan, phase
// 2). A cheque number belongs to the account it is drawn on, whatever wrote
// it: vendor payments, bank withdrawals and pay runs all take their numbers
// here, so one number is used once per account. A voided cheque keeps its
// number. The tables are the bank module's (bank.cheques, bank.cheque_books).
package cheques

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// What writes a cheque.
const (
	SourceAP      = "ap"      // a vendor payment
	SourceBank    = "bank"    // a withdrawal entered on the bank page
	SourcePayroll = "payroll" // a pay run
	SourceSpoiled = "spoiled" // nothing: a form damaged, lost or voided by hand
)

// Doc is the document a cheque belongs to.
type Doc struct{ Source, ID string }

// Item is one cheque of a document.
type Item struct {
	Number string
	Payee  string
	Amount platform.Money
}

// Issue is what a document's cheques have in common.
type Issue struct {
	Account  string // GL code of the account they are drawn on
	EntryID  string // the entry taking them out of the account, "" when none yet
	Date     string
	Currency string
	Memo     string
}

func refuse(code, format string, args ...any) error {
	return gl_domain.Refuse("cheque."+code, format, args...)
}

var numberRe = regexp.MustCompile(`^[0-9]{1,12}$`)

// parse reads a cheque number: digits only. Leading zeros are kept for
// display but do not make another number.
func parse(number string) (string, int64, error) {
	number = strings.TrimSpace(number)
	if !numberRe.MatchString(number) {
		return "", 0, refuse("bad_number", "a cheque number has 1 to 12 digits and nothing else")
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil || n < 1 {
		return "", 0, refuse("bad_number", "a cheque number starts at 1")
	}
	return number, n, nil
}

func format(n int64, digits int) string { return fmt.Sprintf("%0*d", digits, n) }

// account returns the id of the account cheques are drawn on: an asset
// account (bank or cash), never a credit card.
func account(ctx context.Context, tx platform.Tx, code string) (string, error) {
	a, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
		Types: []glapi.AccountType{glapi.AccountAsset}, Control: glapi.OpenControl})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		if p.Reason == "type" {
			return "", refuse("not_bank", "cheques are drawn on a bank account; %s is not one", code)
		}
		return "", refuse("bad_account", "%s", p.Msg)
	}
	return a.ID, err
}

// lockBook serializes the use of an account's numbers and returns the next
// one; an account without a book yet gets one at 1.
func lockBook(ctx context.Context, tx platform.Tx, accountID string) (next int64, digits int, err error) {
	cid := string(tx.CompanyID())
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bank.cheque_books (company_id, gl_account_id, next_no) VALUES ($1, $2::uuid, 1)
		ON CONFLICT DO NOTHING`, cid, accountID); err != nil {
		return 0, 0, fmt.Errorf("cheques: open book: %w", err)
	}
	err = tx.QueryRowContext(ctx, `SELECT next_no, digits FROM bank.cheque_books
		WHERE company_id = $1 AND gl_account_id = $2::uuid FOR UPDATE`, cid, accountID).Scan(&next, &digits)
	if err != nil {
		return 0, 0, fmt.Errorf("cheques: lock book: %w", err)
	}
	return next, digits, nil
}

func setBook(ctx context.Context, tx platform.Tx, accountID string, next int64, digits int) error {
	_, err := tx.ExecContext(ctx, `UPDATE bank.cheque_books SET next_no = $3, digits = $4
		WHERE company_id = $1 AND gl_account_id = $2::uuid`, string(tx.CompanyID()), accountID, next, digits)
	if err != nil {
		return fmt.Errorf("cheques: save book: %w", err)
	}
	return nil
}

// row is a registered cheque as the rules see it.
type row struct {
	id, accountID, number, source, docID, status, date, payee, entryID string
	no                                                                 int64
	amount                                                             string
}

const rowCols = `id::text, gl_account_id::text, number, number_no, source, COALESCE(doc_id::text, ''),
	status, cheque_date::text, payee, COALESCE(gl_entry_id::text, ''), COALESCE(amount::text, '')`

func (r *row) scan(s interface{ Scan(...any) error }) error {
	return s.Scan(&r.id, &r.accountID, &r.number, &r.no, &r.source, &r.docID,
		&r.status, &r.date, &r.payee, &r.entryID, &r.amount)
}

func byNumber(ctx context.Context, tx platform.Tx, accountID string, no int64) (*row, error) {
	var r row
	err := r.scan(tx.QueryRowContext(ctx, `SELECT `+rowCols+` FROM bank.cheques
		WHERE company_id = $1 AND gl_account_id = $2::uuid AND number_no = $3`,
		string(tx.CompanyID()), accountID, no))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cheques: look up number: %w", err)
	}
	return &r, nil
}

// taken says who has a number. It names no one for a pay cheque: payroll is
// only open to administrators.
func taken(r *row) error {
	who := r.payee
	switch r.source {
	case SourcePayroll:
		who = "payroll"
	case SourceSpoiled:
		who = "spoiled cheque"
	}
	d := r.date
	if who != "" {
		d += ", " + who
	}
	if r.status == "void" {
		d += ", void"
	}
	return refuse("number_taken", "cheque %s was already used on this account (%s)", r.number, d)
}

// Set makes a document's cheques exactly the given ones: new numbers are
// registered, a number the document already has is updated (and issued again
// if it was void), and one it no longer has is voided. A number another
// document used, void or not, is refused. Without items every cheque of the
// document is voided.
func Set(ctx context.Context, tx platform.Tx, d Doc, is Issue, items []Item) error {
	keep := map[string]bool{}
	if len(items) > 0 {
		accountID, err := account(ctx, tx, is.Account)
		if err != nil {
			return err
		}
		// Under this lock no other document can take a number of the account.
		next, digits, err := lockBook(ctx, tx, accountID)
		if err != nil {
			return err
		}
		for _, it := range items {
			number, no, err := parse(it.Number)
			if err != nil {
				return err
			}
			r, err := byNumber(ctx, tx, accountID, no)
			if err != nil {
				return err
			}
			switch {
			case r == nil:
				id, err := insert(ctx, tx, d, accountID, number, no, "issued", is, it)
				if err != nil {
					return err
				}
				keep[id] = true
			case r.source == d.Source && r.docID == d.ID && !keep[r.id]:
				if _, err := tx.ExecContext(ctx, `
					UPDATE bank.cheques SET number = $2, payee = $3, amount = $4, currency = $5, cheque_date = $6,
					       memo = $7, gl_entry_id = COALESCE(NULLIF($8, '')::uuid, gl_entry_id),
					       status = 'issued', voided_at = NULL
					WHERE id = $1::uuid`, r.id, number, it.Payee, it.Amount.String(), is.Currency,
					is.Date, is.Memo, is.EntryID); err != nil {
					return fmt.Errorf("cheques: update: %w", err)
				}
				keep[r.id] = true
			case d.Source == SourceBank && r.source == SourcePayroll && r.status == "issued" &&
				r.entryID == "" && sameAmount(r.amount, it.Amount):
				// The withdrawal is the pay cheque leaving the account, not
				// another cheque.
				if _, err := tx.ExecContext(ctx, `UPDATE bank.cheques SET gl_entry_id = $2::uuid WHERE id = $1::uuid`,
					r.id, is.EntryID); err != nil {
					return fmt.Errorf("cheques: link pay cheque: %w", err)
				}
			default:
				return taken(r)
			}
			if no >= next {
				next, digits = no+1, len(number)
			}
		}
		if err := setBook(ctx, tx, accountID, next, digits); err != nil {
			return err
		}
	}
	have, err := ofDoc(ctx, tx, d)
	if err != nil {
		return err
	}
	for _, r := range have {
		if r.status == "void" || keep[r.id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bank.cheques SET status = 'void', voided_at = now()
			WHERE id = $1::uuid`, r.id); err != nil {
			return fmt.Errorf("cheques: void: %w", err)
		}
	}
	return nil
}

// Void voids every cheque of a document; the numbers stay used.
func Void(ctx context.Context, tx platform.Tx, d Doc) error { return Set(ctx, tx, d, Issue{}, nil) }

// Unlink gives the pay cheques a voided withdrawal had paid back to waiting:
// the cheque itself still stands.
func Unlink(ctx context.Context, tx platform.Tx, entryID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE bank.cheques SET gl_entry_id = NULL
		WHERE company_id = $1 AND gl_entry_id = $2::uuid AND source = 'payroll'`, string(tx.CompanyID()), entryID)
	if err != nil {
		return fmt.Errorf("cheques: unlink: %w", err)
	}
	return nil
}

// Check refuses numbers that Set would refuse, before the document is final.
func Check(ctx context.Context, tx platform.Tx, d Doc, accountCode string, numbers []string) error {
	accountID, err := account(ctx, tx, accountCode)
	if err != nil {
		return err
	}
	for _, s := range numbers {
		_, no, err := parse(s)
		if err != nil {
			return err
		}
		r, err := byNumber(ctx, tx, accountID, no)
		if err != nil {
			return err
		}
		if r != nil && (r.source != d.Source || r.docID != d.ID) {
			return taken(r)
		}
	}
	return nil
}

func sameAmount(have string, m platform.Money) bool {
	h, ok := platform.NewMoneyFromString(have)
	return ok && h.Equal(m)
}

func ofDoc(ctx context.Context, tx platform.Tx, d Doc) ([]row, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+rowCols+` FROM bank.cheques
		WHERE company_id = $1 AND source = $2 AND doc_id = $3::uuid ORDER BY number_no FOR UPDATE`,
		string(tx.CompanyID()), d.Source, d.ID)
	if err != nil {
		return nil, fmt.Errorf("cheques: read document: %w", err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := r.scan(rows); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func insert(ctx context.Context, tx platform.Tx, d Doc, accountID, number string, no int64, status string, is Issue, it Item) (string, error) {
	amount := ""
	if d.Source != SourceSpoiled {
		amount = it.Amount.String()
	}
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO bank.cheques (company_id, gl_account_id, number, number_no, source, doc_id, gl_entry_id,
		       payee, amount, currency, cheque_date, memo, status, voided_at, created_by)
		VALUES ($1, $2::uuid, $3, $4, $5, NULLIF($6, '')::uuid, NULLIF($7, '')::uuid, $8, NULLIF($9, '')::numeric,
		       $10, $11::date, $12, $13, CASE WHEN $13 = 'void' THEN now() END, NULLIF($14, '')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), accountID, number, no, d.Source, d.ID, is.EntryID,
		it.Payee, amount, is.Currency, is.Date, is.Memo, status, string(tx.UserID())).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("cheques: register: %w", err)
	}
	return id, nil
}

// firstFree is the first unused number from next on.
func firstFree(ctx context.Context, tx platform.Tx, accountID string, next int64) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number_no FROM bank.cheques
		WHERE company_id = $1 AND gl_account_id = $2::uuid AND number_no >= $3 ORDER BY number_no`,
		string(tx.CompanyID()), accountID, next)
	if err != nil {
		return 0, fmt.Errorf("cheques: next number: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
		if n != next {
			break
		}
		next++
	}
	return next, rows.Err()
}
