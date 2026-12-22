package reporting

import (
	"strings"
	"testing"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

func m(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return v
}

func acct(code, name string, t glapi.AccountType, g glapi.ReportGroup, parent string, amts ...string) glapi.AccountAmounts {
	a := glapi.AccountAmounts{ReportAccount: glapi.ReportAccount{
		Code: code, Name: name, Type: t, Group: g, ParentCode: parent, IsActive: true}}
	for _, s := range amts {
		a.Amounts = append(a.Amounts, m(s))
	}
	return a
}

// outline renders a statement as indented "key/code amounts [total]" lines.
func outline(nodes []Node, depth int, b *strings.Builder) {
	for _, n := range nodes {
		label := n.Key
		if n.Kind == "account" {
			label = n.Code
		}
		b.WriteString(strings.Repeat("  ", depth) + n.Kind + ":" + label)
		if len(n.Amounts) > 0 {
			b.WriteString(" " + strings.Join(n.Amounts, ","))
		}
		if len(n.Total) > 0 {
			b.WriteString(" =" + strings.Join(n.Total, ","))
		}
		b.WriteString("\n")
		outline(n.Children, depth+1, b)
	}
}

func render(st Statement) string {
	var b strings.Builder
	outline(st.Rows, 0, &b)
	return b.String()
}

func wantOutline(t *testing.T, st Statement, want string) {
	t.Helper()
	got := render(st)
	want = strings.TrimLeft(want, "\n")
	if got != want {
		t.Errorf("statement:\n%s\nwant:\n%s", got, want)
	}
}

func TestProfitAndLoss(t *testing.T) {
	cols := []glapi.DateRange{{From: "2026-01-01", To: "2026-01-31"}, {From: "2026-02-01", To: "2026-02-28"}}
	accts := []glapi.AccountAmounts{
		acct("1000", "Cash", glapi.AccountAsset, glapi.GroupCash, "", "500", "100"),
		acct("4000", "Sales", glapi.AccountIncome, glapi.GroupIncome, "", "-1000", "-200"),
		acct("4100", "Interest", glapi.AccountIncome, glapi.GroupOtherIncome, "", "0", "-5"),
		acct("5000", "Cost of sales", glapi.AccountExpense, glapi.GroupCostOfSales, "", "400", "0"),
		acct("6000", "Payroll", glapi.AccountExpense, glapi.GroupExpense, "", "10", "0"),
		acct("6010", "IT", glapi.AccountExpense, glapi.GroupExpense, "6000", "90", "50"),
		acct("6020", "Finance", glapi.AccountExpense, glapi.GroupExpense, "6000", "0", "0"),
		acct("6100", "Rent", glapi.AccountExpense, glapi.GroupExpense, "", "0", "0"),
	}
	st := ProfitAndLoss(accts, cols, false)
	wantOutline(t, st, `
section:income =1000,200
  account:4000 1000,200
section:cogs =400,0
  account:5000 400,0
summary:gross_profit 600,200
section:expense =100,50
  account:6000 10,0 =100,50
    account:6010 90,50
summary:net_operating_income 500,150
section:other_income =0,5
  account:4100 0,5
summary:net_other_income 0,5
summary:net_income 500,155
`)
	if len(st.Columns) != 2 || st.Columns[1].From != "2026-02-01" {
		t.Errorf("columns = %+v", st.Columns)
	}

	// With zero rows shown, the inactive-free zero accounts appear.
	if got := render(ProfitAndLoss(accts, cols, true)); !strings.Contains(got, "account:6020 0,0") || !strings.Contains(got, "account:6100 0,0") {
		t.Errorf("show zero:\n%s", got)
	}
	// No other income or expense: no operating / other lines.
	if got := render(ProfitAndLoss(accts[:2], cols[:1], false)); strings.Contains(got, "net_operating_income") ||
		!strings.Contains(got, "summary:gross_profit 1000") || !strings.Contains(got, "summary:net_income 1000") {
		t.Errorf("income only:\n%s", got)
	}
}

func TestBalanceSheet(t *testing.T) {
	p := glapi.Position{
		FiscalYears:   []int{2026},
		PriorEarnings: []platform.Money{m("-150")},
		Accounts: []glapi.AccountAmounts{
			acct("1000", "Cash", glapi.AccountAsset, glapi.GroupCash, "", "900"),
			acct("1200", "AR", glapi.AccountAsset, glapi.GroupReceivable, "", "0"),
			acct("1300", "ITC", glapi.AccountAsset, glapi.GroupCurrentAsset, "", "50"),
			acct("1500", "Computers", glapi.AccountAsset, glapi.GroupFixedAsset, "", "0"),
			acct("1510", "Cost", glapi.AccountAsset, glapi.GroupFixedAsset, "1500", "1200"),
			acct("1520", "Depreciation", glapi.AccountAsset, glapi.GroupFixedAsset, "1500", "-400"),
			acct("2010", "Visa", glapi.AccountLiability, glapi.GroupCreditCard, "", "-300"),
			acct("2500", "Loan", glapi.AccountLiability, glapi.GroupLongTermLiability, "", "-1000"),
			acct("3200", "Retained", glapi.AccountEquity, glapi.GroupEquity, "", "-150"),
			acct("4000", "Sales", glapi.AccountIncome, glapi.GroupIncome, "", "-500"),
			acct("6000", "Expenses", glapi.AccountExpense, glapi.GroupExpense, "", "350"),
		},
	}
	// Columns sum to zero, as Position guarantees.
	st := BalanceSheet(p, []platform.Date{"2026-06-30"}, false)
	wantOutline(t, st, `
section:assets =1750
  section:current_assets =950
    section:cash =900
      account:1000 900
    account:1300 50
  section:non_current_assets =800
    section:fixed_asset =800
      account:1500 0 =800
        account:1510 1200
        account:1520 -400
section:liabilities_and_equity =1750
  section:liabilities =1300
    section:current_liabilities =300
      section:credit_card =300
        account:2010 300
    section:non_current_liabilities =1000
      account:2500 1000
  section:equity =450
    account:3200 150
    computed:prior_earnings 150
    computed:net_income 150
`)
	if st.Difference[0] != "0" || st.Columns[0].To != "2026-06-30" {
		t.Errorf("difference %v, columns %+v", st.Difference, st.Columns)
	}
}

func TestTrialBalance(t *testing.T) {
	p := glapi.Position{
		FiscalYears:   []int{2027},
		PriorEarnings: []platform.Money{m("-200")},
		Accounts: []glapi.AccountAmounts{
			acct("1000", "Cash", glapi.AccountAsset, glapi.GroupCash, "", "950"),
			acct("1200", "AR", glapi.AccountAsset, glapi.GroupReceivable, "", "0"),
			acct("3100", "CYE", glapi.AccountEquity, glapi.GroupEquity, "", "-700"),
			acct("4000", "Sales", glapi.AccountIncome, glapi.GroupIncome, "", "-50"),
		},
	}
	st := TrialBalance(p, "2027-01-31", false)
	wantOutline(t, st, `
account:1000 950,0
account:3100 0,700
account:4000 0,50
computed:prior_earnings 0,200
summary:total 950,950
`)
	if st.Difference[0] != "0" || st.Columns[0].Label != "debit" || st.Columns[0].To != "2027-01-31" {
		t.Errorf("difference %v, columns %+v", st.Difference, st.Columns)
	}
}
