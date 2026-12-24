package intake

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"citus/core/contracts"
	"citus/core/platform"
)

const (
	// A bank books a movement up to this many days from its entry.
	nearDays = 5
	// A cheque may be cashed long after it was written.
	chequeDays = 180
	// Below this a line is not ticked by itself.
	sureEnough = 0.8
)

// Why a line is not ticked by itself.
const (
	whyNoAccount     = "no_account"
	whyIncomplete    = "incomplete"
	whySplit         = "split_mismatch"
	whyLowConfidence = "low_confidence"
	whyHardToRead    = "hard_to_read"
	whyUnseen        = "amount_unseen"
	whyCheckDoc      = "check_doc"
	whyMaybeDoc      = "maybe_doc"
	whyCheckTransfer = "check_transfer"
	whyCheckDeposit  = "check_deposit"
	whyPeriod        = "period_closed"
	whyBalance       = "balance_off"
	whyCurrency      = "currency_mismatch"
	whyNoBank        = "no_bank_account"
	whyVoided        = "voided"
)

// analysis is what the checks of one document look at.
type analysis struct {
	doc      *Document
	acc      *contracts.BankAccount
	accounts []contracts.BankAccount
	chart    map[string]bool
	lines    []*Line
}

// analyse compares a document's lines with other statements and the books
// and proposes what to do with each. It may be run at any time: what a
// person decided is kept, everything else is worked out again.
func (s *Service) analyse(ctx context.Context, tx platform.Tx, d *Document) (*analysis, error) {
	a := &analysis{doc: d, chart: map[string]bool{}}
	var err error
	if a.accounts, err = s.books.BankAccounts(ctx, tx); err != nil {
		return nil, err
	}
	for i := range a.accounts {
		if a.accounts[i].ID == d.AccountID {
			a.acc = &a.accounts[i]
		}
	}
	chart, err := s.books.CounterAccounts(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, c := range chart {
		a.chart[c.Code] = true
	}
	if a.lines, err = loadLines(ctx, tx, d.ID); err != nil {
		return nil, err
	}
	if err := s.takeBackVoided(ctx, tx, a); err != nil {
		return nil, err
	}
	var open []*Line
	for _, l := range a.lines {
		switch l.Status {
		case lnPending, lnExisting, lnDuplicate:
			voided := slices.Contains(l.Reasons, whyVoided)
			l.Status, l.Reasons = lnPending, nil
			if voided {
				l.Reasons = []string{whyVoided}
			}
			l.ledgerLine, l.LedgerEntryID, l.LedgerLabel, l.DuplicateOf = "", "", "", ""
			if !l.Edited {
				l.Action, l.AccountCode, l.TaxCode, l.SuggestedBy = contracts.BankEntry, "", "", ""
				l.Splits, l.PartyID, l.Settle, l.ReceiptLines, l.OtherAccountID = nil, "", nil, nil, ""
			}
			open = append(open, l)
		}
	}
	if a.acc != nil {
		if open, err = s.findDuplicates(ctx, tx, a, open); err != nil {
			return nil, err
		}
		if open, err = s.findBooked(ctx, tx, a, open); err != nil {
			return nil, err
		}
	}
	if err := s.propose(ctx, tx, a, open); err != nil {
		return nil, err
	}
	if err := s.judge(ctx, tx, a, open); err != nil {
		return nil, err
	}
	pending := 0
	for _, l := range a.lines {
		if l.Status == lnPending {
			pending++
		} else {
			l.Ticked = false
		}
		if err := saveLine(ctx, tx, l); err != nil {
			return nil, err
		}
	}
	if d.Status == stReview || d.Status == stDone {
		next := stReview
		if pending == 0 {
			next = stDone
		}
		if next != d.Status {
			d.Status = next
			return a, setStatus(ctx, tx, d.ID, next, d.ErrorCode, d.ErrorDetail)
		}
	}
	return a, nil
}

// takeBackVoided reopens the lines whose entry was voided on its own page.
func (s *Service) takeBackVoided(ctx context.Context, tx platform.Tx, a *analysis) error {
	var ids []string
	for _, l := range a.lines {
		if l.Status == lnPosted {
			ids = append(ids, l.LedgerEntryID)
		}
	}
	live, err := s.books.Live(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, l := range a.lines {
		if l.Status == lnPosted && !live[l.LedgerEntryID] {
			l.reopen()
			l.Reasons = []string{whyVoided}
			l.tickUser = false
		}
	}
	return nil
}

// reopen makes a posted line one to be decided again, keeping how it was
// posted as the proposal.
func (l *Line) reopen() {
	l.Status, l.Edited, l.seq = lnPending, true, l.seq+1
	l.ledgerLine, l.LedgerEntryID, l.LedgerLabel = "", "", ""
	l.PostedKind, l.PostedID, l.PostedNo, l.Ticked = "", "", "", false
}

// findDuplicates sets aside the lines a statement uploaded earlier has.
func (s *Service) findDuplicates(ctx context.Context, tx platform.Tx, a *analysis, open []*Line) ([]*Line, error) {
	var prints, ids []string
	for _, l := range open {
		prints = append(prints, l.fingerprint)
		if l.fitid != "" {
			ids = append(ids, l.fitid)
		}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT COALESCE(l.duplicate_of, l.id)::text, l.document_id::text, l.fingerprint, l.fitid, l.amount::text, d.file_name
		FROM intake.lines l JOIN intake.documents d ON d.id = l.document_id
		WHERE d.company_id = $1::uuid AND d.account_id = $2::uuid AND d.id <> $3::uuid AND d.status <> 'discarded'
		  AND d.created_at <= (SELECT created_at FROM intake.documents WHERE id = $3::uuid)
		  AND (l.fingerprint = ANY($4::text[]) OR l.fitid = ANY($5::text[]))
		ORDER BY d.created_at, l.line_no`, company(tx), a.acc.ID, a.doc.ID, prints, ids)
	if err != nil {
		return nil, fmt.Errorf("intake: other statements: %w", err)
	}
	defer func() { _ = rows.Close() }()
	type other struct{ id, doc, fitid, file, amount string }
	byPrint, byID := map[string]map[string][]other{}, map[string]other{}
	var docs []string // the earliest first
	for rows.Next() {
		var o other
		var print string
		if err := rows.Scan(&o.id, &o.doc, &print, &o.fitid, &o.amount, &o.file); err != nil {
			return nil, err
		}
		if byPrint[print] == nil {
			byPrint[print] = map[string][]other{}
		}
		byPrint[print][o.doc] = append(byPrint[print][o.doc], o)
		if !slices.Contains(docs, o.doc) {
			docs = append(docs, o.doc)
		}
		if o.fitid != "" {
			byID[o.fitid] = o
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The same shop twice in a day is two lines in each statement: the nth
	// one here repeats the nth one there.
	nth := map[string]int{}
	return slices.DeleteFunc(open, func(l *Line) bool {
		mark := func(o other) bool {
			l.Status, l.DuplicateOf, l.DuplicateDoc, l.DuplicateFile = lnDuplicate, o.id, o.doc, o.file
			return true
		}
		n := nth[l.fingerprint]
		nth[l.fingerprint]++
		if o, ok := byID[l.fitid]; ok && l.fitid != "" {
			if m, _ := platform.NewMoneyFromString(o.amount); m.Equal(l.Amount) {
				return mark(o)
			}
		}
		for _, doc := range docs {
			same := byPrint[l.fingerprint][doc]
			if n < len(same) && (l.fitid == "" || same[n].fitid == "") {
				return mark(same[n])
			}
		}
		return false
	}), nil
}

// findBooked sets aside the lines that are in the books already: a movement
// of the same amount within a few days that no other line stands for.
func (s *Service) findBooked(ctx context.Context, tx platform.Tx, a *analysis, open []*Line) ([]*Line, error) {
	if len(open) == 0 {
		return open, nil
	}
	from, to, back := open[0].Date, open[0].Date, nearDays
	for _, l := range open {
		from, to = min(from, l.Date), max(to, l.Date)
		if l.ChequeNo != "" {
			back = chequeDays
		}
	}
	moves, err := s.books.Movements(ctx, tx, a.acc.ID, platform.Date(addDays(from, -back)), platform.Date(addDays(to, nearDays)))
	if err != nil || len(moves) == 0 {
		return open, err
	}
	ids := make([]string, len(moves))
	for i, m := range moves {
		ids[i] = m.LineID
	}
	// What the duplicates here repeat is accounted for.
	repeated := map[string]bool{}
	for _, l := range a.lines {
		if l.DuplicateOf != "" {
			repeated[l.DuplicateOf] = true
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT ledger_line_id::text, document_id::text, id::text FROM intake.lines
		WHERE company_id = $1::uuid AND ledger_line_id = ANY($2::uuid[]) AND status IN ('posted', 'existing')
		  AND NOT (document_id = $3::uuid AND status = 'existing')`, company(tx), ids, a.doc.ID)
	if err != nil {
		return nil, fmt.Errorf("intake: matched entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	here, elsewhere := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var id, doc, line string
		if err := rows.Scan(&id, &doc, &line); err != nil {
			return nil, err
		}
		if doc == a.doc.ID || repeated[line] {
			here[id] = true
		} else {
			elsewhere[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	type pair struct{ line, move, cost int }
	var pairs []pair
	for i, l := range open {
		if l.ForceNew {
			continue
		}
		for j, m := range moves {
			if here[m.LineID] || !m.Amount.Equal(l.Amount) {
				continue
			}
			gap := days(string(m.Date), l.Date)
			cheque := l.ChequeNo != "" && strings.TrimLeft(l.ChequeNo, "0") == strings.TrimLeft(m.ChequeNo, "0")
			cost := max(gap, -gap) * 10
			switch {
			case cheque && gap >= -nearDays && gap <= chequeDays:
				cost -= 10_000
			case l.ChequeNo != "" && m.ChequeNo != "" && !cheque, gap < -nearDays, gap > nearDays:
				continue
			case elsewhere[m.LineID]:
				// Another statement has it; two copies agree on the day.
				if gap < -1 || gap > 1 {
					continue
				}
				cost += 5_000
			case sharesWord(l.Description, m.Party+" "+m.Memo):
				cost -= 5
			}
			pairs = append(pairs, pair{i, j, cost})
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int { return x.cost - y.cost })
	taken, booked := map[int]bool{}, map[int]bool{}
	for _, p := range pairs {
		if booked[p.line] || taken[p.move] {
			continue
		}
		taken[p.move], booked[p.line] = true, true
		l, m := open[p.line], moves[p.move]
		l.Status, l.ledgerLine, l.LedgerEntryID = lnExisting, m.LineID, m.EntryID
		l.LedgerLabel = clean(strings.Join([]string{m.EntryNo, string(m.Date), first(m.Party, m.Memo)}, " · "), 200)
	}
	return slices.DeleteFunc(open, func(l *Line) bool { return l.Status == lnExisting }), nil
}

var notNames = map[string]bool{"INC": true, "LTD": true, "LLC": true, "CORP": true, "THE": true, "AND": true, "LTEE": true,
	"CANADA": true, "SERVICES": true, "COMPANY": true, "GROUP": true, "PAYMENT": true, "BANK": true, "TRANSFER": true, "DEPOSIT": true, "WITH": true, "FROM": true}

func names(s string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r > 127)
	}), func(w string) bool { return len(w) < 3 || notNames[w] })
}

// sharesWord reports whether a description names somebody.
func sharesWord(description, name string) bool {
	d := names(description)
	return slices.ContainsFunc(names(name), func(w string) bool { return slices.Contains(d, w) })
}

var (
	payHint  = regexp.MustCompile(`(?i)\b(transfer|tfr|trsf|payment|pymt|pmt|paiement|virement|thank you|merci)\b`)
	cardHint = regexp.MustCompile(`(?i)\b(visa|mastercard|master card|amex|american express|credit card|c/c|mc)\b`)
	notOwn   = regexp.MustCompile(`(?i)\b(e-?transfer|etrf|interac|visa debit)\b`)
)

type rule struct{ account, tax string }

// propose says what each open line that nobody edited should become.
func (s *Service) propose(ctx context.Context, tx platform.Tx, a *analysis, open []*Line) error {
	rules := map[string]rule{}
	rows, err := tx.QueryContext(ctx, `SELECT merchant, direction, account_code, tax_code FROM intake.rules WHERE company_id = $1::uuid`, company(tx))
	if err != nil {
		return fmt.Errorf("intake: rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m, way string
		var r rule
		if err := rows.Scan(&m, &way, &r.account, &r.tax); err != nil {
			return err
		}
		rules[way+m] = r
	}
	if err := rows.Err(); err != nil {
		return err
	}
	key := func(l *Line) string {
		m := merchant(l.Description)
		if m == "" {
			return ""
		}
		if l.in() {
			return "in" + m
		}
		return "out" + m
	}
	// What a person chose for one line counts for the others of the merchant
	// at once.
	for _, l := range a.lines {
		if l.Edited && l.Action == contracts.BankEntry && len(l.Splits) == 0 && l.AccountCode != "" && l.Status != lnSkipped {
			if k := key(l); k != "" {
				rules[k] = rule{l.AccountCode, l.TaxCode}
			}
		}
	}

	var receipts []contracts.OpenReceipt
	var invoices, bills []contracts.OpenDoc
	var others []elsewhere
	if a.acc != nil {
		if !a.acc.Card {
			if receipts, err = s.books.Undeposited(ctx, tx, a.acc.Currency); err != nil {
				return err
			}
			if invoices, err = s.books.OpenDocs(ctx, tx, true, a.acc.Currency); err != nil {
				return err
			}
		}
		if bills, err = s.books.OpenDocs(ctx, tx, false, a.acc.Currency); err != nil {
			return err
		}
		if others, err = otherSides(ctx, tx, a, open); err != nil {
			return err
		}
	}
	// What edited lines settle is spoken for.
	spoken := map[string]bool{}
	for _, l := range open {
		if l.Edited {
			for _, x := range l.Settle {
				spoken[x.DocID] = true
			}
			for _, x := range l.ReceiptLines {
				spoken[x] = true
			}
		}
	}
	for _, l := range open {
		if l.Edited {
			continue
		}
		if a.acc != nil && (l.proposeDeposit(receipts, spoken) || l.proposeTransfer(a, others)) {
			continue
		}
		r, known := rules[key(l)]
		known = known && key(l) != "" && a.chart[r.account]
		if a.acc != nil {
			docs, action := bills, contracts.BankPayment
			if l.in() {
				docs, action = invoices, contracts.BankReceipt
			}
			if l.proposeDoc(docs, action, known, spoken) {
				continue
			}
		}
		if known {
			l.AccountCode, l.TaxCode, l.SuggestedBy = r.account, r.tax, "rule"
		} else if a.chart[l.aiAccount] {
			l.AccountCode, l.TaxCode, l.SuggestedBy = l.aiAccount, l.aiTax, "ai"
			if l.aiConf == nil || *l.aiConf < sureEnough {
				l.Reasons = append(l.Reasons, whyLowConfidence)
			}
		}
	}
	return nil
}

// proposeDeposit matches money received with receipts waiting in undeposited
// funds: one of them, or several that add up in only one way.
func (l *Line) proposeDeposit(receipts []contracts.OpenReceipt, spoken map[string]bool) bool {
	if !l.in() {
		return false
	}
	var near []contracts.OpenReceipt
	var exact []contracts.OpenReceipt
	for _, r := range receipts {
		if gap := days(string(r.Date), l.Date); spoken[r.LineID] || gap < -1 || gap > 45 {
			continue
		}
		if r.Amount.Equal(l.Amount) {
			exact = append(exact, r)
		} else if zero(r.Amount) > 0 && r.Amount.Cmp(l.Amount) < 0 {
			near = append(near, r)
		}
	}
	take := func(rs []contracts.OpenReceipt) bool {
		l.Action, l.SuggestedBy = contracts.BankDeposit, "match"
		for _, r := range rs {
			l.ReceiptLines = append(l.ReceiptLines, r.LineID)
			spoken[r.LineID] = true
		}
		return true
	}
	if len(exact) > 0 {
		if len(exact) > 1 {
			l.Reasons = append(l.Reasons, whyCheckDeposit)
		}
		return take(exact[:1])
	}
	near = near[max(0, len(near)-10):]
	var found []contracts.OpenReceipt
	ways := 0
	for set := 1; set < 1<<len(near) && ways < 2; set++ {
		sum := platform.ZeroMoney()
		var some []contracts.OpenReceipt
		for i, r := range near {
			if set&(1<<i) != 0 {
				sum, some = sum.Add(r.Amount), append(some, r)
			}
		}
		if sum.Equal(l.Amount) {
			ways, found = ways+1, some
		}
	}
	if ways != 1 {
		return false
	}
	l.Reasons = append(l.Reasons, whyCheckDeposit)
	return take(found)
}

// elsewhere is an undecided line of another own account.
type elsewhere struct {
	account, date string
	amount        platform.Money
	used          bool
}

func otherSides(ctx context.Context, tx platform.Tx, a *analysis, open []*Line) ([]elsewhere, error) {
	var out []elsewhere
	rows, err := tx.QueryContext(ctx, `
		SELECT d.account_id::text, l.tx_date::text, l.amount::text
		FROM intake.lines l JOIN intake.documents d ON d.id = l.document_id
		WHERE d.company_id = $1::uuid AND d.status = 'review' AND l.status = 'pending' AND d.account_id <> $2::uuid
		ORDER BY l.tx_date`, company(tx), a.acc.ID)
	if err != nil {
		return nil, fmt.Errorf("intake: other accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var e elsewhere
		var amount string
		if err := rows.Scan(&e.account, &e.date, &amount); err != nil {
			return nil, err
		}
		e.amount, _ = platform.NewMoneyFromString(amount)
		out = append(out, e)
	}
	return out, rows.Err()
}

// proposeTransfer recognizes money moved between own accounts, a card's
// payment included.
func (l *Line) proposeTransfer(a *analysis, others []elsewhere) bool {
	if notOwn.MatchString(l.Description) {
		return false
	}
	hint := payHint.MatchString(l.Description) || cardHint.MatchString(l.Description)
	account := func(id string) *contracts.BankAccount {
		for i, b := range a.accounts {
			if b.ID == id && b.Active && b.Currency == a.acc.Currency {
				return &a.accounts[i]
			}
		}
		return nil
	}
	take := func(id string, reasons ...string) bool {
		l.Action, l.OtherAccountID, l.SuggestedBy = contracts.BankTransfer, id, "match"
		l.Reasons = append(l.Reasons, reasons...)
		return true
	}
	// The other statement shows the other side.
	for i := range others {
		o := &others[i]
		gap := days(o.date, l.Date)
		if o.used || gap < -nearDays || gap > nearDays || !o.amount.Equal(neg(l.Amount)) || account(o.account) == nil {
			continue
		}
		if hint {
			o.used = true
			return take(o.account)
		}
	}
	if !hint {
		return false
	}
	// Only one account it can be.
	var may []string
	for _, b := range a.accounts {
		if b.ID == a.acc.ID || account(b.ID) == nil {
			continue
		}
		switch {
		case a.acc.Card && l.in() && !b.Card, // the card is paid from a bank account
			!a.acc.Card && !l.in() && b.Card && cardHint.MatchString(l.Description):
			may = append(may, b.ID)
		}
	}
	if len(may) == 0 {
		return false
	}
	return take(may[0], whyCheckTransfer)
}

// proposeDoc matches a line with an unpaid invoice or bill of its amount.
func (l *Line) proposeDoc(docs []contracts.OpenDoc, action string, known bool, spoken map[string]bool) bool {
	var same, named []contracts.OpenDoc
	for _, d := range docs {
		if spoken[d.ID] || !d.Balance.Equal(abs(l.Amount)) || days(string(d.Date), l.Date) < -nearDays {
			continue
		}
		same = append(same, d)
		if sharesWord(l.Description, d.Party) {
			named = append(named, d)
		}
	}
	if len(same) == 0 {
		return false
	}
	pick := same
	if len(named) > 0 {
		pick = named
	} else if known {
		// The merchant is known and the amount is a coincidence, or not.
		l.Reasons = append(l.Reasons, whyMaybeDoc)
		return false
	}
	d := pick[0]
	l.Action, l.PartyID, l.SuggestedBy = action, d.PartyID, "match"
	l.Settle = []contracts.BankSettle{{DocID: d.ID, Number: d.Number, Amount: d.Balance}}
	spoken[d.ID] = true
	if len(named) != 1 {
		l.Reasons = append(l.Reasons, whyCheckDoc)
	}
	return true
}

// missing says what a line still needs before it can be posted, "" nothing.
func (l *Line) missing(chart map[string]bool) string {
	switch l.Action {
	case contracts.BankEntry:
		if len(l.Splits) == 0 {
			if !chart[l.AccountCode] {
				return whyNoAccount
			}
			return ""
		}
		sum := platform.ZeroMoney()
		for _, x := range l.Splits {
			if !chart[x.Account] {
				return whyNoAccount
			}
			sum = sum.Add(x.Amount)
		}
		if !sum.Equal(l.Amount) {
			return whySplit
		}
	case contracts.BankReceipt, contracts.BankPayment:
		sum := platform.ZeroMoney()
		for _, x := range l.Settle {
			sum = sum.Add(x.Amount)
		}
		if l.PartyID == "" || len(l.Settle) == 0 || sum.Cmp(abs(l.Amount)) > 0 || l.in() != (l.Action == contracts.BankReceipt) {
			return whyIncomplete
		}
	case contracts.BankTransfer:
		if l.OtherAccountID == "" {
			return whyIncomplete
		}
	case contracts.BankDeposit:
		if len(l.ReceiptLines) == 0 || !l.in() {
			return whyIncomplete
		}
	}
	return ""
}

// judge ticks the lines that can be approved as they are, and says why the
// others are not ticked.
func (s *Service) judge(ctx context.Context, tx platform.Tx, a *analysis, open []*Line) error {
	periods := map[string]bool{}
	_, off := balance(a.doc, a.lines)
	for _, l := range open {
		stop := l.missing(a.chart)
		if stop != "" {
			l.Reasons = append(l.Reasons, stop)
		}
		isOpen, seen := periods[l.Date]
		if !seen {
			var err error
			if isOpen, err = s.books.OpenPeriod(ctx, tx, platform.Date(l.Date)); err != nil {
				return err
			}
			periods[l.Date] = isOpen
		}
		if !isOpen {
			stop = whyPeriod
			l.Reasons = append(l.Reasons, whyPeriod)
		}
		if a.acc == nil {
			stop = whyNoBank
		}
		if !l.Edited {
			if l.readConf != nil && *l.readConf < sureEnough {
				l.Reasons = append(l.Reasons, whyHardToRead)
			}
			if !l.seen {
				l.Reasons = append(l.Reasons, whyUnseen)
			}
			if off {
				l.Reasons = append(l.Reasons, whyBalance)
			}
			if a.acc != nil && a.doc.Currency != "" && a.doc.Currency != a.acc.Currency {
				l.Reasons = append(l.Reasons, whyCurrency)
			}
		}
		switch {
		case stop != "":
			l.Ticked = false
		case l.tickUser:
		case l.Edited:
			l.Ticked = !slices.Contains(l.Reasons, whyVoided)
		default:
			l.Ticked = len(l.Reasons) == 0
		}
	}
	return nil
}

// balance checks opening + movements = closing; off is by how much it is
// wrong, false when it is right or cannot be told.
func balance(d *Document, lines []*Line) (difference *platform.Money, off bool) {
	if d.Opening == nil || d.Closing == nil {
		return nil, false
	}
	sum := *d.Opening
	for _, l := range lines {
		sum = sum.Add(l.Amount)
	}
	diff := d.Closing.Sub(sum)
	return &diff, zero(diff) != 0
}
