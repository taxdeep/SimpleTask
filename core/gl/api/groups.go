package glapi

// ReportGroup places an account in the financial statements (migration
// 0009). Each account type has a fixed set of groups, in statement order.
type ReportGroup string

const (
	GroupCash              ReportGroup = "cash"
	GroupReceivable        ReportGroup = "receivable"
	GroupCurrentAsset      ReportGroup = "current_asset"
	GroupFixedAsset        ReportGroup = "fixed_asset"
	GroupOtherAsset        ReportGroup = "other_asset"
	GroupPayable           ReportGroup = "payable"
	GroupCreditCard        ReportGroup = "credit_card"
	GroupCurrentLiability  ReportGroup = "current_liability"
	GroupLongTermLiability ReportGroup = "long_term_liability"
	GroupEquity            ReportGroup = "equity"
	GroupIncome            ReportGroup = "income"
	GroupOtherIncome       ReportGroup = "other_income"
	GroupCostOfSales       ReportGroup = "cogs"
	GroupExpense           ReportGroup = "expense"
	GroupOtherExpense      ReportGroup = "other_expense"
)

// ReportGroups lists the groups of each account type, in statement order.
// It must match the check constraint ck_gl_accounts_report_group.
var ReportGroups = map[AccountType][]ReportGroup{
	AccountAsset:     {GroupCash, GroupReceivable, GroupCurrentAsset, GroupFixedAsset, GroupOtherAsset},
	AccountLiability: {GroupPayable, GroupCreditCard, GroupCurrentLiability, GroupLongTermLiability},
	AccountEquity:    {GroupEquity},
	AccountIncome:    {GroupIncome, GroupOtherIncome},
	AccountExpense:   {GroupCostOfSales, GroupExpense, GroupOtherExpense},
}

// GroupOf reports whether g is a group of account type t.
func GroupOf(t AccountType, g ReportGroup) bool {
	for _, x := range ReportGroups[t] {
		if x == g {
			return true
		}
	}
	return false
}
