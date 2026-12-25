package intake

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/platform"
)

// Rules are what is remembered about merchants: the account and tax code of
// the money that goes to one or comes from it. They come from approved lines
// (learn), from what was booked by hand before (Candidates, Adopt) and from
// the merchants page. A bank may write a merchant in several ways; the others
// are names (aliases) of the one that has the rules.

const (
	wayIn  = "in"
	wayOut = "out"

	fromManual = "manual"
	fromBooks  = "books"

	// How far back Candidates looks.
	learnYears = 3
)

func way(in bool) string {
	if in {
		return wayIn
	}
	return wayOut
}

// Rule is what is remembered for one direction of a merchant.
type Rule struct {
	Merchant    string    `json:"merchant"`
	Direction   string    `json:"direction"`
	AccountCode string    `json:"account_code"`
	TaxCode     string    `json:"tax_code"`
	Uses        int       `json:"uses"`
	Source      string    `json:"source"`
	UpdatedAt   time.Time `json:"updated_at"`
	// Usable is false when the account can no longer be booked to; the rule
	// is then not applied.
	Usable bool `json:"usable"`
}

// MerchantName is another spelling of a merchant.
type MerchantName struct {
	Alias    string `json:"alias"`
	Merchant string `json:"merchant"`
}

// Memory is everything remembered about the merchants of a company.
type Memory struct {
	Rules []Rule         `json:"rules"`
	Names []MerchantName `json:"names"`
}

// real is the merchant a name stands for.
func (m *Memory) real(name string) string {
	for _, n := range m.Names {
		if n.Alias == name {
			return n.Merchant
		}
	}
	return name
}

func (m *Memory) find(merchant, direction string) *Rule {
	for i := range m.Rules {
		if m.Rules[i].Merchant == merchant && m.Rules[i].Direction == direction {
			return &m.Rules[i]
		}
	}
	return nil
}

func (m *Memory) has(merchant string) bool {
	return m.find(merchant, wayIn) != nil || m.find(merchant, wayOut) != nil
}

// remembered reads the rules and names; chart are the accounts that can be
// booked to.
func remembered(ctx context.Context, tx platform.Tx, chart map[string]bool) (*Memory, error) {
	m := &Memory{Rules: []Rule{}, Names: []MerchantName{}}
	rows, err := tx.QueryContext(ctx, `SELECT merchant, direction, account_code, tax_code, uses, source, updated_at
		FROM intake.rules WHERE company_id = $1::uuid ORDER BY merchant, direction DESC`, company(tx))
	if err != nil {
		return nil, fmt.Errorf("intake: rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r Rule
		if err := rows.Scan(&r.Merchant, &r.Direction, &r.AccountCode, &r.TaxCode, &r.Uses, &r.Source, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Usable = chart[r.AccountCode]
		m.Rules = append(m.Rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names, err := tx.QueryContext(ctx, `SELECT alias, merchant FROM intake.merchant_names WHERE company_id = $1::uuid ORDER BY alias`, company(tx))
	if err != nil {
		return nil, fmt.Errorf("intake: merchant names: %w", err)
	}
	defer func() { _ = names.Close() }()
	for names.Next() {
		var n MerchantName
		if err := names.Scan(&n.Alias, &n.Merchant); err != nil {
			return nil, err
		}
		m.Names = append(m.Names, n)
	}
	return m, names.Err()
}

func (s *Service) chart(ctx context.Context, tx platform.Tx) (map[string]bool, error) {
	list, err := s.books.CounterAccounts(ctx, tx)
	out := make(map[string]bool, len(list))
	for _, a := range list {
		out[a.Code] = true
	}
	return out, err
}

// Memory returns what is remembered.
func (s *Service) Memory(ctx context.Context, tx platform.Tx) (*Memory, error) {
	chart, err := s.chart(ctx, tx)
	if err != nil {
		return nil, err
	}
	return remembered(ctx, tx, chart)
}

// learn remembers the account a person approved for a merchant.
func learn(ctx context.Context, tx platform.Tx, l *Line) error {
	m := merchant(l.Description)
	if l.Action != contracts.BankEntry || len(l.Splits) > 0 || m == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO intake.rules (company_id, merchant, direction, account_code, tax_code, updated_by)
		VALUES ($1, COALESCE((SELECT merchant FROM intake.merchant_names WHERE company_id = $1::uuid AND alias = $2), $2), $3, $4, $5, NULLIF($6,'')::uuid)
		ON CONFLICT (company_id, merchant, direction) DO UPDATE SET account_code = excluded.account_code, tax_code = excluded.tax_code,
		       uses = intake.rules.uses + 1, source = 'approved', updated_at = now(), updated_by = excluded.updated_by`,
		company(tx), m, way(l.in()), l.AccountCode, l.TaxCode, string(tx.UserID()))
	if err != nil {
		return fmt.Errorf("intake: remember merchant: %w", err)
	}
	return nil
}

// checkRule refuses an account or tax code a line could not be booked with.
func (s *Service) checkRule(ctx context.Context, tx platform.Tx, rules ...RuleInput) error {
	chart, err := s.chart(ctx, tx)
	if err != nil {
		return err
	}
	taxes, err := s.books.TaxCodes(ctx, tx)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.Direction != wayIn && r.Direction != wayOut {
			return refuse("bad_request", "unknown direction")
		}
		if !chart[r.AccountCode] {
			return refuse("no_account", "choose an account of the chart")
		}
		if r.TaxCode != "" && !slices.ContainsFunc(taxes, func(t contracts.TaxCodeInfo) bool { return t.Code == r.TaxCode }) {
			return refuse("bad_tax", "unknown tax code")
		}
	}
	return nil
}

func (s *Service) auditRule(ctx context.Context, tx platform.Tx, action, merchant string, before, after any) error {
	return s.audit.Record(ctx, tx, audit.Entry{Action: "intake.merchant." + action, Entity: "intake.rules", EntityID: merchant, Before: before, After: after})
}

// RuleInput is a rule as a person wants it. From is the name of a candidate
// before it was changed.
type RuleInput struct {
	Merchant    string `json:"merchant"`
	Direction   string `json:"direction"`
	AccountCode string `json:"account_code"`
	TaxCode     string `json:"tax_code"`
	From        string `json:"from"`
}

// SaveRule changes the account and tax code of a rule.
func (s *Service) SaveRule(ctx context.Context, tx platform.Tx, in RuleInput) (*Memory, error) {
	if err := s.checkRule(ctx, tx, in); err != nil {
		return nil, err
	}
	m, err := s.Memory(ctx, tx)
	if err != nil {
		return nil, err
	}
	was := m.find(in.Merchant, in.Direction)
	if was == nil {
		return nil, refuse("not_found", "nothing is remembered for this merchant")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE intake.rules SET account_code = $4, tax_code = $5, source = $6, updated_at = now(), updated_by = NULLIF($7,'')::uuid
		WHERE company_id = $1::uuid AND merchant = $2 AND direction = $3`,
		company(tx), in.Merchant, in.Direction, in.AccountCode, in.TaxCode, fromManual, string(tx.UserID())); err != nil {
		return nil, fmt.Errorf("intake: change rule: %w", err)
	}
	if err := s.auditRule(ctx, tx, "change", in.Merchant, was, in); err != nil {
		return nil, err
	}
	return s.Memory(ctx, tx)
}

// DeleteRule forgets one direction of a merchant, and with the last one its
// other spellings.
func (s *Service) DeleteRule(ctx context.Context, tx platform.Tx, merchant, direction string) (*Memory, error) {
	m, err := s.Memory(ctx, tx)
	if err != nil {
		return nil, err
	}
	was := m.find(merchant, direction)
	if was == nil {
		return nil, refuse("not_found", "nothing is remembered for this merchant")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.rules WHERE company_id = $1::uuid AND merchant = $2 AND direction = $3`, company(tx), merchant, direction); err != nil {
		return nil, fmt.Errorf("intake: delete rule: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.merchant_names WHERE company_id = $1::uuid AND merchant = $2
		AND NOT EXISTS (SELECT 1 FROM intake.rules WHERE company_id = $1::uuid AND merchant = $2)`, company(tx), merchant); err != nil {
		return nil, fmt.Errorf("intake: delete names: %w", err)
	}
	if err := s.auditRule(ctx, tx, "delete", merchant, was, nil); err != nil {
		return nil, err
	}
	return s.Memory(ctx, tx)
}

// addName makes alias, and what was a name of it, a name of merchant.
func addName(ctx context.Context, tx platform.Tx, alias, merchant string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE intake.merchant_names SET merchant = $3 WHERE company_id = $1::uuid AND merchant = $2`, company(tx), alias, merchant); err != nil {
		return fmt.Errorf("intake: merchant names: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO intake.merchant_names (company_id, alias, merchant, created_by) VALUES ($1, $2, $3, NULLIF($4,'')::uuid)
		ON CONFLICT (company_id, alias) DO UPDATE SET merchant = excluded.merchant`, company(tx), alias, merchant, string(tx.UserID())); err != nil {
		return fmt.Errorf("intake: merchant name: %w", err)
	}
	return nil
}

// Merge makes one merchant a spelling of another. Where both have a rule for
// a direction, the one of into stays.
func (s *Service) Merge(ctx context.Context, tx platform.Tx, from, into string) (*Memory, error) {
	m, err := s.Memory(ctx, tx)
	if err != nil {
		return nil, err
	}
	if from == into || !m.has(from) || !m.has(into) {
		return nil, refuse("not_found", "choose two merchants of the list")
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO intake.rules (company_id, merchant, direction, account_code, tax_code, uses, source, updated_at, updated_by)
		SELECT company_id, $3, direction, account_code, tax_code, uses, source, now(), NULLIF($4,'')::uuid
		FROM intake.rules WHERE company_id = $1::uuid AND merchant = $2
		ON CONFLICT (company_id, merchant, direction) DO UPDATE SET uses = intake.rules.uses + excluded.uses`,
		company(tx), from, into, string(tx.UserID())); err != nil {
		return nil, fmt.Errorf("intake: merge rules: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.rules WHERE company_id = $1::uuid AND merchant = $2`, company(tx), from); err != nil {
		return nil, fmt.Errorf("intake: merge rules: %w", err)
	}
	if err := addName(ctx, tx, from, into); err != nil {
		return nil, err
	}
	if err := s.auditRule(ctx, tx, "merge", into, map[string]string{"merchant": from}, map[string]string{"merchant": into}); err != nil {
		return nil, err
	}
	return s.Memory(ctx, tx)
}

// SplitName makes a spelling a merchant of its own again. It starts without
// a rule.
func (s *Service) SplitName(ctx context.Context, tx platform.Tx, alias string) (*Memory, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM intake.merchant_names WHERE company_id = $1::uuid AND alias = $2`, company(tx), alias)
	if err != nil {
		return nil, fmt.Errorf("intake: split name: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, refuse("not_found", "no such name")
	}
	if err := s.auditRule(ctx, tx, "split", alias, nil, nil); err != nil {
		return nil, err
	}
	return s.Memory(ctx, tx)
}

// Candidate is a rule that what was booked by hand suggests.
type Candidate struct {
	Merchant    string `json:"merchant"`
	Direction   string `json:"direction"`
	AccountCode string `json:"account_code"`
	TaxCode     string `json:"tax_code"`
	Count       int    `json:"count"` // booked this way
	Total       int    `json:"total"` // booked at all
	Last        string `json:"last"`
	Example     string `json:"example"`
	// Printed: the name is the bank's own, from a statement line matched with
	// the entry, and not what somebody typed.
	Printed bool `json:"printed"`
}

// Candidates looks through what was booked by hand for merchants without a
// rule. Nothing is remembered before a person agrees (Adopt).
func (s *Service) Candidates(ctx context.Context, tx platform.Tx) ([]Candidate, error) {
	chart, err := s.chart(ctx, tx)
	if err != nil {
		return nil, err
	}
	m, err := remembered(ctx, tx, chart)
	if err != nil {
		return nil, err
	}
	taxes, err := s.books.TaxCodes(ctx, tx)
	if err != nil {
		return nil, err
	}
	taxed := map[string]bool{"": true}
	for _, t := range taxes {
		taxed[t.Code] = true
	}
	booked, err := s.books.Booked(ctx, tx, platform.Date(time.Now().AddDate(-learnYears, 0, 0).Format(time.DateOnly)))
	if err != nil {
		return nil, err
	}
	printed, own, err := statementNames(ctx, tx)
	if err != nil {
		return nil, err
	}
	type how struct{ account, tax string }
	type group struct {
		c    Candidate
		uses map[how]int
		last map[how]string
	}
	groups := map[string]*group{}
	var order []*group
	for _, b := range booked { // the latest first
		if own[b.EntryID] || !chart[b.Account] || !taxed[b.TaxCode] {
			continue
		}
		text, fromBank := printed[b.EntryID], true
		if merchant(text) == "" {
			text, fromBank = b.Description, false
		}
		name := m.real(merchant(text))
		dir := way(zero(b.Amount) > 0)
		if name == "" || m.find(name, dir) != nil {
			continue
		}
		g := groups[dir+name]
		if g == nil {
			g = &group{c: Candidate{Merchant: name, Direction: dir, Last: string(b.Date), Example: clean(text, 120)}, uses: map[how]int{}, last: map[how]string{}}
			groups[dir+name] = g
			order = append(order, g)
		}
		if fromBank && !g.c.Printed {
			g.c.Printed, g.c.Example = true, clean(text, 120)
		}
		h := how{b.Account, b.TaxCode}
		if g.uses[h] == 0 {
			g.last[h] = string(b.Date)
		}
		g.uses[h]++
		g.c.Total++
	}
	out := make([]Candidate, 0, len(order))
	for _, g := range order {
		for h, n := range g.uses {
			better := n > g.c.Count
			if n == g.c.Count {
				was := how{g.c.AccountCode, g.c.TaxCode}
				better = g.last[h] > g.last[was] || g.last[h] == g.last[was] && h.account+h.tax < was.account+was.tax
			}
			if better {
				g.c.AccountCode, g.c.TaxCode, g.c.Count = h.account, h.tax, n
			}
		}
		out = append(out, g.c)
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if a.Total != b.Total {
			return b.Total - a.Total
		}
		return strings.Compare(a.Merchant, b.Merchant)
	})
	return out, nil
}

// statementNames gives the statement text of the entries statement lines were
// matched with, and the entries smart entry posted itself: those it knows.
func statementNames(ctx context.Context, tx platform.Tx) (printed map[string]string, own map[string]bool, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT ledger_entry_id::text, description, status = 'posted' FROM intake.lines
		WHERE company_id = $1::uuid AND ledger_entry_id IS NOT NULL AND status IN ('posted', 'existing')`, company(tx))
	if err != nil {
		return nil, nil, fmt.Errorf("intake: matched lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	printed, own = map[string]string{}, map[string]bool{}
	for rows.Next() {
		var id, text string
		var posted bool
		if err := rows.Scan(&id, &text, &posted); err != nil {
			return nil, nil, err
		}
		if posted {
			own[id] = true
		} else {
			printed[id] = text
		}
	}
	return printed, own, rows.Err()
}

const maxAdopt = 2000

// Adopt remembers the candidates a person agreed to. One whose merchant has a
// rule by now is left alone. A changed name keeps the old one as a spelling.
func (s *Service) Adopt(ctx context.Context, tx platform.Tx, list []RuleInput) (added int, m *Memory, err error) {
	if len(list) == 0 || len(list) > maxAdopt {
		return 0, nil, refuse("nothing_chosen", "choose at least one merchant")
	}
	if err := s.checkRule(ctx, tx, list...); err != nil {
		return 0, nil, err
	}
	if m, err = s.Memory(ctx, tx); err != nil {
		return 0, nil, err
	}
	for _, in := range list {
		name := merchant(clean(in.Merchant, 200))
		if name == "" {
			return 0, nil, refuse("bad_merchant", in.Merchant)
		}
		name = m.real(name)
		from := merchant(clean(in.From, 200))
		if from != "" && from != name && !m.has(from) && m.real(from) == from {
			if err := addName(ctx, tx, from, name); err != nil {
				return 0, nil, err
			}
			for i := range m.Names {
				if m.Names[i].Merchant == from {
					m.Names[i].Merchant = name
				}
			}
			m.Names = append(m.Names, MerchantName{from, name})
		}
		if m.find(name, in.Direction) != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO intake.rules (company_id, merchant, direction, account_code, tax_code, uses, source, updated_by)
			VALUES ($1, $2, $3, $4, $5, 0, $6, NULLIF($7,'')::uuid)`,
			company(tx), name, in.Direction, in.AccountCode, in.TaxCode, fromBooks, string(tx.UserID())); err != nil {
			return 0, nil, fmt.Errorf("intake: adopt rule: %w", err)
		}
		m.Rules = append(m.Rules, Rule{Merchant: name, Direction: in.Direction, AccountCode: in.AccountCode, TaxCode: in.TaxCode})
		added++
	}
	if err := s.auditRule(ctx, tx, "adopt", "", nil, list); err != nil {
		return 0, nil, err
	}
	m, err = s.Memory(ctx, tx)
	return added, m, err
}

const pastPerCall = 80

// pastFor picks what the model is told about earlier bookings: the merchants
// that share a word with one of the lines first, then the most used ones.
func pastFor(past []Rule, lines []toSuggest) []Rule {
	like := map[int]bool{}
	idx := make([]int, 0, len(past))
	for i, r := range past {
		if !r.Usable {
			continue
		}
		idx = append(idx, i)
		like[i] = slices.ContainsFunc(lines, func(l toSuggest) bool { return sharesWord(l.Description, r.Merchant) })
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		if like[a] != like[b] {
			if like[a] {
				return -1
			}
			return 1
		}
		return past[b].Uses - past[a].Uses
	})
	out := make([]Rule, 0, min(len(idx), pastPerCall))
	for _, i := range idx[:min(len(idx), pastPerCall)] {
		out = append(out, past[i])
	}
	return out
}
