package reporting

import (
	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Statements (v0.17): the income statement, balance sheet and trial balance
// as trees the UI renders as they are — sections, accounts with their
// sub-accounts, totals and computed lines — over any number of columns.
// Amounts are base currency, on each line's natural side: assets, expenses
// and debits positive; liabilities, equity and income credit-positive.

// Column is one amount column: a date range (income statement) or an as-of
// date (To only). The trial balance's columns are Label "debit" / "credit".
type Column struct {
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Label string `json:"label,omitempty"`
}

// Node is one line of a statement.
//   - section: a heading (Key) with Children and a Total line;
//   - account: Amounts are the account's own; with sub-accounts (Children)
//     Total is the account and its sub-accounts together;
//   - computed: a figure that is not an account (Key: net_income,
//     prior_earnings);
//   - summary: a result line (Key: gross_profit, net_income, total, …).
type Node struct {
	Kind     string   `json:"kind"`
	Key      string   `json:"key,omitempty"`
	Code     string   `json:"code,omitempty"`
	Name     string   `json:"name,omitempty"`
	Inactive bool     `json:"inactive,omitempty"`
	Amounts  []string `json:"amounts,omitempty"`
	Total    []string `json:"total,omitempty"`
	Children []Node   `json:"children,omitempty"`
}

// Statement is a report: its columns and lines. Difference, when present,
// is what keeps it from balancing per column (all "0" when it ties out).
type Statement struct {
	Kind       string   `json:"kind"`
	Columns    []Column `json:"columns"`
	Rows       []Node   `json:"rows"`
	Difference []string `json:"difference,omitempty"`
}

type amounts []platform.Money

func strs(a amounts) []string {
	out := make([]string, len(a))
	for i, m := range a {
		out[i] = m.String()
	}
	return out
}

func (a amounts) add(b amounts) amounts {
	out := make(amounts, len(a))
	for i := range a {
		out[i] = a[i].Add(b[i])
	}
	return out
}

func (a amounts) sub(b amounts) amounts {
	out := make(amounts, len(a))
	for i := range a {
		out[i] = a[i].Sub(b[i])
	}
	return out
}

func (a amounts) neg() amounts { return zeroAmounts(len(a)).sub(a) }

func (a amounts) zero() bool {
	for _, m := range a {
		if !m.IsZero() {
			return false
		}
	}
	return true
}

func zeroAmounts(n int) amounts {
	out := make(amounts, n)
	for i := range out {
		out[i] = platform.ZeroMoney()
	}
	return out
}

// creditNatural types are shown credit-positive.
func creditNatural(t glapi.AccountType) bool {
	return t == glapi.AccountLiability || t == glapi.AccountEquity || t == glapi.AccountIncome
}

// builder places accounts into statement sections.
type builder struct {
	accts    []glapi.AccountAmounts
	n        int
	showZero bool
}

// natural is an account's amounts on its natural side.
func (b builder) natural(a glapi.AccountAmounts) amounts {
	if creditNatural(a.Type) {
		return amounts(a.Amounts).neg()
	}
	return amounts(a.Amounts)
}

// group returns the account lines of a report group (sub-accounts under
// their parent) and the group's total.
func (b builder) group(g glapi.ReportGroup) ([]Node, amounts) {
	var in []glapi.AccountAmounts
	codes := map[string]bool{}
	for _, a := range b.accts {
		if a.Group == g {
			in = append(in, a)
			codes[a.Code] = true
		}
	}
	kids := map[string][]glapi.AccountAmounts{}
	var top []glapi.AccountAmounts
	for _, a := range in {
		if a.ParentCode != "" && codes[a.ParentCode] {
			kids[a.ParentCode] = append(kids[a.ParentCode], a)
		} else {
			top = append(top, a)
		}
	}
	total := zeroAmounts(b.n)
	var nodes []Node
	for _, a := range top {
		own := b.natural(a)
		sum := own
		var children []Node
		for _, k := range kids[a.Code] {
			ka := b.natural(k)
			sum = sum.add(ka)
			if b.visible(k, ka) {
				children = append(children, b.leaf(k, ka))
			}
		}
		total = total.add(sum)
		if len(children) == 0 && !b.visible(a, sum) {
			continue
		}
		node := b.leaf(a, own)
		if len(children) > 0 {
			node.Children = children
			node.Total = strs(sum)
		}
		nodes = append(nodes, node)
	}
	return nodes, total
}

func (b builder) visible(a glapi.AccountAmounts, amt amounts) bool {
	return !amt.zero() || (b.showZero && a.IsActive)
}

func (b builder) leaf(a glapi.AccountAmounts, amt amounts) Node {
	return Node{Kind: "account", Code: a.Code, Name: a.Name, Inactive: !a.IsActive, Amounts: strs(amt)}
}

// section is a heading over parts; it is left out when it has no lines.
type part struct {
	nodes []Node
	total amounts
}

func section(key string, n int, parts ...part) (Node, amounts, bool) {
	node := Node{Kind: "section", Key: key}
	total := zeroAmounts(n)
	for _, p := range parts {
		node.Children = append(node.Children, p.nodes...)
		total = total.add(p.total)
	}
	node.Total = strs(total)
	return node, total, len(node.Children) > 0
}

// groupSection is a section holding one report group's accounts.
func (b builder) groupSection(key string, g glapi.ReportGroup) part {
	nodes, total := b.group(g)
	if len(nodes) == 0 {
		return part{total: total}
	}
	node, _, _ := section(key, b.n, part{nodes, total})
	return part{nodes: []Node{node}, total: total}
}

// flat is a report group's accounts listed straight under the enclosing
// section, as QuickBooks lists "other current assets".
func (b builder) flat(g glapi.ReportGroup) part {
	nodes, total := b.group(g)
	return part{nodes, total}
}

// sub wraps parts into a nested section, kept only when it has lines.
func (b builder) sub(key string, parts ...part) part {
	node, total, ok := section(key, b.n, parts...)
	if !ok {
		return part{total: total}
	}
	return part{nodes: []Node{node}, total: total}
}

func summary(key string, a amounts) Node {
	return Node{Kind: "summary", Key: key, Amounts: strs(a)}
}

// ProfitAndLoss builds the income statement over date ranges.
func ProfitAndLoss(accts []glapi.AccountAmounts, cols []glapi.DateRange, showZero bool) Statement {
	b := builder{accts: accts, n: len(cols), showZero: showZero}
	st := Statement{Kind: "profit_loss"}
	for _, c := range cols {
		st.Columns = append(st.Columns, Column{From: string(c.From), To: string(c.To)})
	}
	income := b.sub("income", b.flat(glapi.GroupIncome))
	cogs := b.sub("cogs", b.flat(glapi.GroupCostOfSales))
	gross := income.total.sub(cogs.total)
	expense := b.sub("expense", b.flat(glapi.GroupExpense))
	operating := gross.sub(expense.total)
	otherIn := b.sub("other_income", b.flat(glapi.GroupOtherIncome))
	otherEx := b.sub("other_expense", b.flat(glapi.GroupOtherExpense))
	otherNet := otherIn.total.sub(otherEx.total)

	st.Rows = append(st.Rows, income.nodes...)
	st.Rows = append(st.Rows, cogs.nodes...)
	st.Rows = append(st.Rows, summary("gross_profit", gross))
	st.Rows = append(st.Rows, expense.nodes...)
	if len(otherIn.nodes)+len(otherEx.nodes) > 0 {
		st.Rows = append(st.Rows, summary("net_operating_income", operating))
		st.Rows = append(st.Rows, otherIn.nodes...)
		st.Rows = append(st.Rows, otherEx.nodes...)
		st.Rows = append(st.Rows, summary("net_other_income", otherNet))
	}
	st.Rows = append(st.Rows, summary("net_income", operating.add(otherNet)))
	return st
}

// BalanceSheet builds the balance sheet as of dates.
func BalanceSheet(p glapi.Position, asOf []platform.Date, showZero bool) Statement {
	n := len(asOf)
	b := builder{accts: p.Accounts, n: n, showZero: showZero}
	st := Statement{Kind: "balance_sheet"}
	for _, d := range asOf {
		st.Columns = append(st.Columns, Column{To: string(d)})
	}

	current := b.sub("current_assets",
		b.groupSection("cash", glapi.GroupCash),
		b.groupSection("receivable", glapi.GroupReceivable),
		b.flat(glapi.GroupCurrentAsset))
	nonCurrent := b.sub("non_current_assets",
		b.groupSection("fixed_asset", glapi.GroupFixedAsset),
		b.flat(glapi.GroupOtherAsset))
	assets, assetTotal, _ := section("assets", n, current, nonCurrent)

	currentLiab := b.sub("current_liabilities",
		b.groupSection("payable", glapi.GroupPayable),
		b.groupSection("credit_card", glapi.GroupCreditCard),
		b.flat(glapi.GroupCurrentLiability))
	longTerm := b.sub("non_current_liabilities", b.flat(glapi.GroupLongTermLiability))
	liabilities := b.sub("liabilities", currentLiab, longTerm)

	// Equity: the accounts, then profit not yet closed into them.
	eq := b.flat(glapi.GroupEquity)
	pl := zeroAmounts(n)
	for _, a := range p.Accounts {
		if a.Type == glapi.AccountIncome || a.Type == glapi.AccountExpense {
			pl = pl.add(amounts(a.Amounts))
		}
	}
	prior := amounts(p.PriorEarnings).neg()
	netIncome := pl.neg()
	if !prior.zero() {
		eq.nodes = append(eq.nodes, Node{Kind: "computed", Key: "prior_earnings", Amounts: strs(prior)})
		eq.total = eq.total.add(prior)
	}
	eq.nodes = append(eq.nodes, Node{Kind: "computed", Key: "net_income", Amounts: strs(netIncome)})
	eq.total = eq.total.add(netIncome)
	equity := b.sub("equity", eq)

	liabEq, liabEqTotal, _ := section("liabilities_and_equity", n, liabilities, equity)
	st.Rows = []Node{assets, liabEq}
	st.Difference = strs(assetTotal.sub(liabEqTotal))
	return st
}

// TrialBalance builds the trial balance as of a date: every account's
// balance on its debit or credit side, earlier years' unclosed profit as
// one line, and the totals.
func TrialBalance(p glapi.Position, asOf platform.Date, showZero bool) Statement {
	st := Statement{Kind: "trial_balance", Columns: []Column{
		{To: string(asOf), Label: "debit"}, {To: string(asOf), Label: "credit"}}}
	debit, credit := platform.ZeroMoney(), platform.ZeroMoney()
	sides := func(m platform.Money) []string {
		if m.Cmp(platform.ZeroMoney()) >= 0 {
			debit = debit.Add(m)
			return []string{m.String(), "0"}
		}
		c := platform.ZeroMoney().Sub(m)
		credit = credit.Add(c)
		return []string{"0", c.String()}
	}
	for _, a := range p.Accounts {
		m := a.Amounts[0]
		if m.IsZero() && !(showZero && a.IsActive) {
			continue
		}
		st.Rows = append(st.Rows, Node{Kind: "account", Code: a.Code, Name: a.Name,
			Inactive: !a.IsActive, Amounts: sides(m)})
	}
	if m := p.PriorEarnings[0]; !m.IsZero() {
		st.Rows = append(st.Rows, Node{Kind: "computed", Key: "prior_earnings", Amounts: sides(m)})
	}
	st.Rows = append(st.Rows, Node{Kind: "summary", Key: "total", Amounts: []string{debit.String(), credit.String()}})
	st.Difference = []string{debit.Sub(credit).String()}
	return st
}
