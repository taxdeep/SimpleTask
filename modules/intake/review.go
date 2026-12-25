package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/platform"
)

// Review is a document with everything its page shows.
type Review struct {
	Document
	Account    *contracts.BankAccount `json:"account"`
	Lines      []*Line                `json:"lines"`
	Difference *platform.Money        `json:"difference"` // nil: cannot be told
	Warnings   []string               `json:"warnings"`
	// Rows are the first rows of a CSV whose columns are not known.
	Rows [][]string `json:"rows,omitempty"`
	// Bill is set for a bill once it has been read; it has no lines.
	Bill *BillReview `json:"bill,omitempty"`
}

func review(a *analysis) Review {
	r := Review{Document: *a.doc, Account: a.acc, Lines: a.lines, Warnings: []string{}}
	for _, l := range a.lines {
		r.Counts[l.Status]++
	}
	diff, off := balance(a.doc, a.lines)
	r.Difference = diff
	if off {
		r.Warnings = append(r.Warnings, whyBalance)
	}
	if a.acc != nil {
		if a.doc.Currency != "" && a.doc.Currency != a.acc.Currency {
			r.Warnings = append(r.Warnings, whyCurrency)
		}
		if n := lastDigits(a.acc.Number); n != "" && a.doc.AccountHint != "" && n != a.doc.AccountHint {
			r.Warnings = append(r.Warnings, "account_differs")
		}
	}
	return r
}

// Get returns a document as it was last checked.
func (s *Service) Get(ctx context.Context, tx platform.Tx, id string) (Review, error) {
	d, err := getDoc(ctx, tx, id, false)
	if err != nil {
		return Review{}, err
	}
	if d.Kind == kindBill {
		r := Review{Document: d, Lines: []*Line{}, Warnings: []string{}}
		if d.Status == stReview || d.Status == stDone {
			r.Bill, err = s.reviewBill(ctx, tx, id)
		}
		return r, err
	}
	a := &analysis{doc: &d}
	if a.lines, err = loadLines(ctx, tx, id); err != nil {
		return Review{}, err
	}
	if a.accounts, err = s.books.BankAccounts(ctx, tx); err != nil {
		return Review{}, err
	}
	for i := range a.accounts {
		if a.accounts[i].ID == d.AccountID {
			a.acc = &a.accounts[i]
		}
	}
	r := review(a)
	if d.Source == "csv" && d.key != "" {
		if b, err := s.files.Read(d.key); err == nil {
			delimiter := ""
			if d.Layout != nil {
				delimiter = d.Layout.Delimiter
			}
			if rows, _, err := readRows(b, delimiter); err == nil {
				rows = trimEnd(rows)
				r.Rows = rows[:min(len(rows), 12)]
			}
		}
	}
	return r, nil
}

func (d *Document) isStatement() error {
	if d.Kind != kindStatement {
		return refuse("wrong_kind", "the document is not a statement")
	}
	return nil
}

// change runs fn on a document under review and checks it again.
func (s *Service) change(ctx context.Context, tx platform.Tx, id string, fn func(d *Document) error) (Review, error) {
	d, err := getDoc(ctx, tx, id, true)
	if err == nil {
		err = d.isStatement()
	}
	if err != nil {
		return Review{}, err
	}
	if d.Status != stReview && d.Status != stDone {
		return Review{}, refuse("busy", "the document is not open for review")
	}
	if err := fn(&d); err != nil {
		return Review{}, err
	}
	a, err := s.analyse(ctx, tx, &d)
	if err != nil {
		return Review{}, err
	}
	return review(a), nil
}

// Refresh checks a document against the books as they are now.
func (s *Service) Refresh(ctx context.Context, tx platform.Tx, id string) (Review, error) {
	d, err := getDoc(ctx, tx, id, true)
	if err != nil {
		return Review{}, err
	}
	if d.Kind == kindBill {
		if err := s.refreshBill(ctx, tx, &d); err != nil {
			return Review{}, err
		}
		return s.Get(ctx, tx, id)
	}
	return s.change(ctx, tx, id, func(*Document) error { return nil })
}

func hasPosted(ctx context.Context, tx platform.Tx, id string) (bool, error) {
	var has bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM intake.lines WHERE document_id = $1::uuid AND status = 'posted')
		OR EXISTS (SELECT 1 FROM intake.bills WHERE document_id = $1::uuid AND posted_id IS NOT NULL)`, id).Scan(&has)
	if err != nil {
		err = fmt.Errorf("intake: posted lines: %w", err)
	}
	return has, err
}

// Header is what a person may correct about a statement; nil leaves it.
type Header struct {
	AccountID *string `json:"account_id"`
	Opening   *string `json:"opening"`
	Closing   *string `json:"closing"`
}

// SetHeader chooses the account of a statement or corrects its balances. A
// CSV file is read again when the account changes from a bank account to a
// card or back: its amounts may be signed the other way.
func (s *Service) SetHeader(ctx context.Context, tx platform.Tx, id string, h Header) (r Review, again bool, err error) {
	r, err = s.change(ctx, tx, id, func(d *Document) error {
		if h.AccountID != nil && *h.AccountID != d.AccountID {
			if has, err := hasPosted(ctx, tx, id); err != nil {
				return err
			} else if has {
				return refuse("has_posted", "lines of this document are posted; take them back first")
			}
			to, err := s.account(ctx, tx, *h.AccountID)
			if err != nil {
				return err
			}
			was := false
			if d.AccountID != "" {
				if from, err := s.account(ctx, tx, d.AccountID); err == nil {
					was = from.Card
				}
			}
			again = d.Source == "csv" && was != to.Card
			d.AccountID = to.ID
		}
		for _, x := range []struct {
			in *string
			to **platform.Money
		}{{h.Opening, &d.Opening}, {h.Closing, &d.Closing}} {
			if x.in == nil {
				continue
			}
			*x.to = nil
			if strings.TrimSpace(*x.in) != "" {
				m, ok := parseAmount(*x.in)
				if !ok {
					return refuse("bad_amount", "not an amount: "+*x.in)
				}
				*x.to = &m
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE intake.documents SET account_id = NULLIF($2,'')::uuid, opening = $3, closing = $4, updated_at = now()
			WHERE id = $1::uuid`, id, d.AccountID, moneyArg(d.Opening), moneyArg(d.Closing))
		return err
	})
	if err == nil && again {
		if err = setStatus(ctx, tx, id, stQueued, "", ""); err == nil {
			r, err = s.Get(ctx, tx, id)
		}
	}
	return r, again, err
}

// SetLayout names the columns of a CSV file and has it read again.
func (s *Service) SetLayout(ctx context.Context, tx platform.Tx, id string, l Layout) error {
	d, err := s.requeue(ctx, tx, id, stMapping, stReview, stDone, stFailed)
	if err != nil {
		return err
	}
	if d.MimeType != "text/plain" || l.Date < 0 || l.Amount < 0 && (l.Out < 0 || l.In < 0) || l.FirstRow < 0 || len(l.Text) == 0 ||
		!slices.ContainsFunc(DateFormats, func(f struct{ Name, layout string }) bool { return f.Name == l.DateFormat }) ||
		!slices.Contains([]string{",", ";", "\t", "|"}, l.Delimiter) {
		return refuse("bad_layout", "choose the columns of the date, the description and the amount")
	}
	l.Set = true
	return saveLayout(ctx, tx, id, &l)
}

// Retry reads a document again from the start; with a kind, as that kind.
func (s *Service) Retry(ctx context.Context, tx platform.Tx, id, kind string) error {
	d, err := s.requeue(ctx, tx, id, stFailed, stReview, stDone, stMapping)
	if err != nil || kind == "" || kind == d.Kind {
		return err
	}
	if err := checkKind(kind, d.MimeType); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.lines WHERE document_id = $1::uuid`, id); err != nil {
		return fmt.Errorf("intake: change kind: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE intake.documents SET kind = $2, account_id = NULL, account_hint = '', bank_name = '', currency = '',
		       period_start = NULL, period_end = NULL, opening = NULL, closing = NULL WHERE id = $1::uuid`, id, kind); err != nil {
		return fmt.Errorf("intake: change kind: %w", err)
	}
	return nil
}

// dropBill forgets what was read of a bill; its proposal is closed.
func (s *Service) dropBill(ctx context.Context, tx platform.Tx, id, why string) error {
	r, err := loadBill(ctx, tx, id)
	if err != nil || r == nil {
		return err
	}
	if err := s.actions.Close(ctx, tx, r.action, why); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.bills WHERE document_id = $1::uuid`, id); err != nil {
		return fmt.Errorf("intake: forget bill: %w", err)
	}
	return nil
}

func (s *Service) requeue(ctx context.Context, tx platform.Tx, id string, from ...string) (Document, error) {
	d, err := getDoc(ctx, tx, id, true)
	if err != nil {
		return d, err
	}
	if !slices.Contains(from, d.Status) {
		return d, refuse("busy", "the document is being read")
	}
	if has, err := hasPosted(ctx, tx, id); err != nil {
		return d, err
	} else if has {
		return d, refuse("has_posted", "lines of this document are posted; take them back first")
	}
	if err := s.dropBill(ctx, tx, id, "Read again"); err != nil {
		return d, err
	}
	return d, setStatus(ctx, tx, id, stQueued, "", "")
}

// Discard removes a document and its file. One with posted lines is the
// proof of their entries and stays. key is the file to delete once the
// transaction is committed.
func (s *Service) Discard(ctx context.Context, tx platform.Tx, id string) (key string, err error) {
	d, err := getDoc(ctx, tx, id, true)
	if err != nil {
		return "", err
	}
	if d.Status == stReading {
		return "", refuse("busy", "the document is being read")
	}
	if has, err := hasPosted(ctx, tx, id); err != nil {
		return "", err
	} else if has {
		return "", refuse("has_posted", "lines of this document are posted; take them back first")
	}
	if err := s.dropBill(ctx, tx, id, "The document was deleted"); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.lines WHERE document_id = $1::uuid`, id); err != nil {
		return "", fmt.Errorf("intake: discard: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE intake.documents SET status = 'discarded', attachment_id = NULL, updated_at = now() WHERE id = $1::uuid`, id); err != nil {
		return "", fmt.Errorf("intake: discard: %w", err)
	}
	if d.attachment != "" {
		if err := s.files.Forget(ctx, tx, d.attachment); err != nil {
			return "", err
		}
	}
	return d.key, s.audit.Record(ctx, tx, audit.Entry{Action: "intake.discard", Entity: "intake.documents", EntityID: id,
		Before: map[string]any{"file_name": d.FileName}})
}

// Edit is what a person changes of a line; nil leaves it.
type Edit struct {
	Date           *string                 `json:"date"`
	Description    *string                 `json:"description"`
	Amount         *string                 `json:"amount"`
	Action         *string                 `json:"action"`
	AccountCode    *string                 `json:"account_code"`
	TaxCode        *string                 `json:"tax_code"`
	Splits         *[]contracts.BankSplit  `json:"splits"`
	PartyID        *string                 `json:"party_id"`
	Settle         *[]contracts.BankSettle `json:"settle"`
	ReceiptLines   *[]string               `json:"receipt_lines"`
	OtherAccountID *string                 `json:"other_account_id"`
	Skip           *bool                   `json:"skip"`
	ForceNew       *bool                   `json:"force_new"`
	Reset          bool                    `json:"reset"` // back to the proposal
}

func (l *Line) apply(e Edit) error {
	if l.Status == lnPosted {
		return refuse("line_posted", "this line is posted; take it back first")
	}
	set := func(to *string, v *string) bool {
		if v == nil || *v == *to {
			return false
		}
		*to = strings.TrimSpace(*v)
		return true
	}
	if e.Reset {
		l.Edited, l.tickUser, l.ForceNew, l.Status, l.Reasons = false, false, false, lnPending, nil
		return nil
	}
	if e.Skip != nil {
		if *e.Skip {
			l.Status = lnSkipped
		} else if l.Status == lnSkipped {
			l.Status = lnPending
		}
		l.tickUser = false
	}
	if e.ForceNew != nil {
		l.ForceNew, l.tickUser = *e.ForceNew, false
	}
	read := false
	if set(&l.Date, e.Date) {
		if !validDate(l.Date) {
			return refuse("bad_date", "not a date: "+l.Date)
		}
		read = true
	}
	if e.Description != nil {
		d := clean(*e.Description, 200)
		read, l.Description = read || d != l.Description, d
	}
	if e.Amount != nil {
		m, ok := parseAmount(*e.Amount)
		if !ok || zero(m) == 0 || !m.Equal(m.RoundToMinorUnits(2)) {
			return refuse("bad_amount", "not an amount: "+*e.Amount)
		}
		if !m.Equal(l.Amount) {
			read, l.Amount = true, m
		}
	}
	if read {
		l.fingerprint, l.seen, l.readConf = fingerprint(l.Date, l.Description, l.Amount), true, nil
	}
	how := false
	if set(&l.Action, e.Action) {
		if !slices.Contains([]string{contracts.BankEntry, contracts.BankReceipt, contracts.BankPayment, contracts.BankTransfer, contracts.BankDeposit}, l.Action) {
			return refuse("bad_action", "unknown kind of line")
		}
		how = true
		l.AccountCode, l.TaxCode, l.Splits, l.PartyID, l.Settle, l.ReceiptLines, l.OtherAccountID = "", "", nil, "", nil, nil, ""
	}
	how = set(&l.AccountCode, e.AccountCode) || how
	how = set(&l.TaxCode, e.TaxCode) || how
	if e.Splits != nil {
		how, l.Splits = true, *e.Splits
	}
	if e.Settle != nil {
		how, l.Settle = true, *e.Settle
		for _, x := range l.Settle {
			if !isUUID(x.DocID) || zero(x.Amount) <= 0 {
				return refuse("bad_amount", "each document needs an amount above 0")
			}
		}
	}
	if e.ReceiptLines != nil {
		how, l.ReceiptLines = true, *e.ReceiptLines
	}
	for _, x := range []struct{ to, v *string }{{&l.PartyID, e.PartyID}, {&l.OtherAccountID, e.OtherAccountID}} {
		if set(x.to, x.v) {
			if *x.to != "" && !isUUID(*x.to) {
				return refuse("bad_request", "not an id")
			}
			how = true
		}
	}
	if how || read {
		l.Edited, l.Reasons, l.ErrorCode, l.ErrorText = true, nil, "", ""
	}
	if how {
		l.SuggestedBy, l.tickUser = "user", false
	}
	return nil
}

func docOfLine(ctx context.Context, tx platform.Tx, id string) (doc string, err error) {
	if isUUID(id) {
		err = tx.QueryRowContext(ctx, `SELECT document_id::text FROM intake.lines WHERE id = $1::uuid AND company_id = $2::uuid`, id, company(tx)).Scan(&doc)
	}
	if doc == "" && (err == nil || errors.Is(err, sql.ErrNoRows)) {
		return "", refuse("not_found", "line not found")
	}
	return doc, err
}

func findLine(ctx context.Context, tx platform.Tx, doc, id string) (*Line, error) {
	lines, err := loadLines(ctx, tx, doc)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		if l.ID == id {
			return l, nil
		}
	}
	return nil, refuse("not_found", "line not found")
}

// EditLine changes one line and checks the document again.
func (s *Service) EditLine(ctx context.Context, tx platform.Tx, id string, e Edit) (Review, error) {
	doc, err := docOfLine(ctx, tx, id)
	if err != nil {
		return Review{}, err
	}
	return s.change(ctx, tx, doc, func(*Document) error {
		l, err := findLine(ctx, tx, doc, id)
		if err != nil {
			return err
		}
		if err := l.apply(e); err != nil {
			return err
		}
		return saveLine(ctx, tx, l)
	})
}

// AddLine adds a line the reading missed.
func (s *Service) AddLine(ctx context.Context, tx platform.Tx, doc string, e Edit) (Review, error) {
	return s.change(ctx, tx, doc, func(*Document) error {
		l := &Line{}
		if e.Date == nil || e.Amount == nil {
			return refuse("bad_request", "a line needs a date and an amount")
		}
		if err := l.apply(Edit{Date: e.Date, Description: e.Description, Amount: e.Amount}); err != nil {
			return err
		}
		return addLines(ctx, tx, doc, []rawLine{{Date: l.Date, Description: l.Description, Amount: l.Amount}})
	})
}

// DeleteLine removes a line that is not on the statement.
func (s *Service) DeleteLine(ctx context.Context, tx platform.Tx, id string) (Review, error) {
	doc, err := docOfLine(ctx, tx, id)
	if err != nil {
		return Review{}, err
	}
	return s.change(ctx, tx, doc, func(*Document) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM intake.lines WHERE id = $1::uuid AND status <> 'posted'`, id)
		if err != nil {
			return fmt.Errorf("intake: delete line: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return refuse("line_posted", "this line is posted; take it back first")
		}
		return nil
	})
}

// Tick remembers which lines are ticked.
func (s *Service) Tick(ctx context.Context, tx platform.Tx, doc string, ids []string, ticked bool) error {
	if _, err := getDoc(ctx, tx, doc, true); err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return !isUUID(id) })
	if _, err := tx.ExecContext(ctx, `UPDATE intake.lines SET ticked = $3, tick_user = TRUE
		WHERE document_id = $1::uuid AND id = ANY($2::uuid[]) AND status = 'pending'`, doc, ids, ticked); err != nil {
		return fmt.Errorf("intake: tick: %w", err)
	}
	return nil
}

// Failure is a line that could not be posted or taken back.
type Failure struct {
	LineID string `json:"line_id"`
	Code   string `json:"code"`
	Text   string `json:"text"`
}

// Outcome is what a batch did, with the document afterwards.
type Outcome struct {
	Done   int       `json:"done"`
	Failed []Failure `json:"failed"`
	Review Review    `json:"review"`
}

// batch runs fn on lines one by one, each in a transaction of its own: one
// that is refused stays, with the reason, and the others go through.
func (s *Service) batch(ctx context.Context, c platform.CompanyID, doc, action string, ids []string,
	fn func(tx platform.Tx, d *Document, l *Line, all []*Line) error) (Outcome, error) {
	out := Outcome{Failed: []Failure{}}
	if len(ids) == 0 {
		return out, refuse("nothing_chosen", "choose at least one line")
	}
	for _, id := range ids {
		err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
			d, err := getDoc(ctx, tx, doc, true)
			if err == nil {
				err = d.isStatement()
			}
			if err != nil {
				return err
			}
			if d.Status != stReview && d.Status != stDone {
				return refuse("busy", "the document is not open for review")
			}
			all, err := loadLines(ctx, tx, doc)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(all, func(l *Line) bool { return l.ID == id })
			if i < 0 {
				return refuse("not_found", "line not found")
			}
			l := all[i]
			if err := fn(tx, &d, l, all); err != nil {
				return err
			}
			l.ErrorCode, l.ErrorText = "", ""
			if err := saveLine(ctx, tx, l); err != nil {
				return err
			}
			return s.audit.Record(ctx, tx, audit.Entry{Action: action, Entity: "intake.lines", EntityID: l.ID,

				// What was proposed, and what a person made of it.
				Before: map[string]any{"ai_account": l.aiAccount, "ai_tax": l.aiTax, "ai_confidence": l.aiConf},
				After: map[string]any{"document": doc, "entry": l.LedgerEntryID, "number": l.PostedNo, "suggested_by": l.SuggestedBy,
					"account": l.AccountCode, "tax": l.TaxCode}})
		})
		if err == nil {
			out.Done++
			continue
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		code, msg := s.refusal(err, "post_failed")
		if code == "intake.busy" {
			return out, err
		}
		out.Failed = append(out.Failed, Failure{LineID: id, Code: code, Text: msg})
		if isUUID(id) {
			if err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE intake.lines SET error_code = $3, error_text = $4 WHERE id = $1::uuid AND document_id = $2::uuid`,
					id, doc, code, clean(msg, 500))
				return err
			}); err != nil {
				return out, err
			}
		}
	}
	err := s.db.InTx(ctx, c, func(tx platform.Tx) (err error) {
		out.Review, err = s.Refresh(ctx, tx, doc)
		return err
	})
	return out, err
}

// Post posts the lines a person approved.
func (s *Service) Post(ctx context.Context, c platform.CompanyID, doc string, ids []string) (Outcome, error) {
	return s.batch(ctx, c, doc, "intake.post", ids, func(tx platform.Tx, d *Document, l *Line, all []*Line) error {
		if l.Status != lnPending {
			return refuse("not_pending", "this line is not waiting to be posted")
		}
		if d.AccountID == "" {
			return refuse("no_bank_account", "choose the bank account of the statement first")
		}
		acc, err := s.account(ctx, tx, d.AccountID)
		if err != nil {
			return err
		}
		chart, err := s.books.CounterAccounts(ctx, tx)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, a := range chart {
			known[a.Code] = true
		}
		if why := l.missing(known); why != "" {
			return refuse(why, "this line is not complete")
		}
		// The books may have changed since the page was opened.
		probe := *l
		a := &analysis{doc: d, acc: &acc, lines: all}
		left, err := s.findBooked(ctx, tx, a, []*Line{&probe})
		if err != nil {
			return err
		}
		if len(left) == 0 {
			return refuse("already_booked", "the books already have this movement: "+probe.LedgerLabel)
		}
		splits := l.Splits
		if len(splits) == 0 {
			splits = []contracts.BankSplit{{Account: l.AccountCode, TaxCode: l.TaxCode, Amount: l.Amount}}
		}
		p, err := s.books.PostBank(ctx, tx, contracts.BankPosting{
			Kind: l.Action, AccountID: d.AccountID, Date: platform.Date(l.Date), Amount: l.Amount, Description: l.Description,
			ChequeNo: l.ChequeNo, IdemKey: fmt.Sprintf("intake:%s:%d", l.ID, l.seq), Splits: splits, Settle: l.Settle,
			PartyID: l.PartyID, OtherAccountID: l.OtherAccountID, ReceiptLines: l.ReceiptLines})
		if err != nil {
			return err
		}
		l.Status, l.Ticked, l.tickUser = lnPosted, false, false
		l.PostedKind, l.PostedID, l.PostedNo, l.LedgerEntryID = p.Kind, p.ID, p.Number, p.EntryID
		moves, err := s.books.Movements(ctx, tx, d.AccountID, platform.Date(l.Date), platform.Date(l.Date))
		if err != nil {
			return err
		}
		for _, m := range moves {
			if m.EntryID == p.EntryID {
				l.ledgerLine = m.LineID
				l.LedgerLabel = m.EntryNo + " · " + string(m.Date)
			}
		}
		return learn(ctx, tx, l)
	})
}

// Undo takes posted lines back: their entries are voided by the ordinary way
// and the lines wait to be decided again. No ids means all of them.
func (s *Service) Undo(ctx context.Context, c platform.CompanyID, doc string, ids []string) (Outcome, error) {
	if len(ids) == 0 {
		if err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
			lines, err := loadLines(ctx, tx, doc)
			ids = nil
			for _, l := range lines {
				if l.Status == lnPosted {
					ids = append(ids, l.ID)
				}
			}
			return err
		}); err != nil {
			return Outcome{}, err
		}
		slices.Reverse(ids)
	}
	return s.batch(ctx, c, doc, "intake.undo", ids, func(tx platform.Tx, d *Document, l *Line, _ []*Line) error {
		if l.Status != lnPosted {
			return refuse("not_posted", "this line is not posted")
		}
		if err := s.books.VoidBank(ctx, tx, contracts.Posted{Kind: l.PostedKind, ID: l.PostedID, Number: l.PostedNo, EntryID: l.LedgerEntryID},
			"Taken back from "+d.FileName); err != nil {
			return err
		}
		l.reopen()
		l.tickUser = true // unticked until somebody ticks it again
		return nil
	})
}

// Choices are what a line can be settled with or is being compared with.
type Choices struct {
	Docs     []contracts.OpenDoc     `json:"docs"`
	Receipts []contracts.OpenReceipt `json:"receipts"`
}

// Choices lists the open documents for a line, those of its amount first.
func (s *Service) Choices(ctx context.Context, tx platform.Tx, id string) (Choices, error) {
	out := Choices{Docs: []contracts.OpenDoc{}, Receipts: []contracts.OpenReceipt{}}
	doc, err := docOfLine(ctx, tx, id)
	if err != nil {
		return out, err
	}
	d, err := getDoc(ctx, tx, doc, false)
	if err != nil {
		return out, err
	}
	l, err := findLine(ctx, tx, doc, id)
	if err != nil {
		return out, err
	}
	acc, err := s.account(ctx, tx, d.AccountID)
	if err != nil {
		return out, err
	}
	if out.Docs, err = s.books.OpenDocs(ctx, tx, l.in(), acc.Currency); err != nil {
		return out, err
	}
	want := abs(l.Amount)
	slices.SortStableFunc(out.Docs, func(a, b contracts.OpenDoc) int {
		x, y := a.Balance.Equal(want), b.Balance.Equal(want)
		switch {
		case x == y:
			return 0
		case x:
			return -1
		}
		return 1
	})
	if l.in() && !acc.Card {
		out.Receipts, err = s.books.Undeposited(ctx, tx, acc.Currency)
	}
	return out, err
}

// SourceOf is the document an entry came from or was matched with.
type SourceOf struct {
	DocumentID string `json:"document_id"`
	FileName   string `json:"file_name"`
	Page       int    `json:"page"`
}

// Sources lists the documents behind an entry.
func (s *Service) Sources(ctx context.Context, tx platform.Tx, entryID string) ([]SourceOf, error) {
	out := make([]SourceOf, 0)
	if !isUUID(entryID) {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, file_name, page FROM (
			SELECT d.id::text, d.file_name, min(l.page) AS page, d.created_at FROM intake.lines l JOIN intake.documents d ON d.id = l.document_id
			WHERE l.company_id = $1::uuid AND l.ledger_entry_id = $2::uuid AND l.status IN ('posted', 'existing') AND d.status <> 'discarded'
			GROUP BY d.id, d.file_name, d.created_at
			UNION ALL
			SELECT d.id::text, d.file_name, 1, d.created_at FROM intake.bills b JOIN intake.documents d ON d.id = b.document_id
			WHERE b.company_id = $1::uuid AND b.entry_id = $2::uuid) x
		ORDER BY created_at`, company(tx), entryID)
	if err != nil {
		return nil, fmt.Errorf("intake: sources: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var x SourceOf
		if err := rows.Scan(&x.DocumentID, &x.FileName, &x.Page); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
