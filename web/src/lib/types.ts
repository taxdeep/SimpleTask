// Types for the accounting API.
//
// Amounts are ALWAYS strings on the wire (ADR D2): the backend serialises
// platform.Money as a JSON string so no float can ever reach the UI.

/** A single currency code (ISO 4217). */
export type CurrencyCode = string;

/** A company (set of books) the user belongs to. */
export interface Company {
  ID: string;
  Name: string;
  BaseCurrency: CurrencyCode;
  Locale: string;
  RequireApproval: boolean;
  /** The acting user's role in THIS company: owner/admin/accountant/viewer,
      or "sysadmin" for a system administrator who is not a member. */
  Role?: string;
  /** UI language of the account: zh (default) or en. */
  Language?: 'zh' | 'en';
  /** Changes with every edit of the profile; sent back with one. */
  Version?: number;
  /** First day of the accounting year, e.g. "2026-01-01". */
  FiscalYearStart?: string;
  /** Company legal mailing address. */
  Address?: string;
  /** YYYY-MM-DD, or '' when not recorded. */
  IncorporationDate?: string;
  /** Tax registration number (e.g. Business Number). */
  TaxID?: string;
  /** Additional currencies allowed besides BaseCurrency. */
  AllowedCurrencies?: string[];
}

/** One line of a trial balance / report row. */
export interface BalanceRow {
  AccountCode: string;
  AccountName: string;
  AccountType: 'asset' | 'liability' | 'equity' | 'income' | 'expense';
  /** Cumulative base debit (string, never a number). */
  Debit: string;
  /** Cumulative base credit (string, never a number). */
  Credit: string;
  /**
   * Set on a derived row that is not a GL account (AccountCode is empty):
   * income/expense not yet closed into equity, which a report needs to
   * balance. Not selectable, no detail.
   */
  Computed?: 'unclosed_earnings' | 'prior_unclosed_earnings';
}

/** One fiscal period of an account's history (account detail report). */
export interface AccountPeriodRow {
  FiscalYear: number;
  PeriodNo: number;
  StartDate: string;
  EndDate: string;
  /** Activity in the period, closing entries excluded. */
  Debit: string;
  Credit: string;
  /** Month-end / year-end closing entries in the period. */
  ClosingDebit: string;
  ClosingCredit: string;
  /** Running balance (debit - credit) at period end, everything included. */
  Balance: string;
}

export interface AccountDetail {
  AccountCode: string;
  AccountName: string;
  AccountType: BalanceRow['AccountType'];
  Periods: AccountPeriodRow[];
}

/** Result of posting or reversing an entry. */
export interface PostedEntry {
  entry_id: string;
  entry_no: string;
  fiscal_year: number;
}

/** One journal entry line as sent to the API. Amounts are strings. */
export interface JournalLine {
  account_code: string;
  /** Debit amount in the line currency (string). "" means zero. */
  debit: string;
  /** Credit amount in the line currency (string). "" means zero. */
  credit: string;
  /** Debit amount in the company base currency (string). */
  base_debit: string;
  /** Credit amount in the company base currency (string). */
  base_credit: string;
  currency: CurrencyCode;
  /** Exchange rate (base per 1 foreign unit), string. "1" for base currency. */
  rate: string;
  contact_id?: string;
  tax_code_id?: string;
  /** Line description. */
  memo?: string;
}

/** A journal entry as sent to the API. */
export interface CreateEntryRequest {
  entry_date: string; // YYYY-MM-DD
  entry_type: 'normal' | 'adjusting' | 'closing' | 'reversal' | 'opening';
  memo: string;
  idempotency_key: string;
  lines: JournalLine[];
}

/** Error payload returned by the API. */
export interface ApiError {
  code: string;
  message: string;
  /** The record the error is about, for the page to open. */
  ref?: string;
}

// ── AR / AP ──────────────────────────────────────────────────────────────────

/** Result of posting an AR invoice. */
export interface ARInvoice {
  ID: string;
  InvoiceNo: string;
  Total: string;
  Status: string;
  GLEntryID: string;
}

/** Result of recording an AR receipt. */
export interface ARReceipt {
  ID: string;
  PaymentNo: string;
  Amount: string;
  Status: string;
  GLEntryID: string;
}

/** Result of posting an AP bill. */
export interface APBill {
  ID: string;
  BillNo: string;
  Total: string;
  Status: string;
  GLEntryID: string;
}

/** Result of recording an AP payment. */
export interface APPayment {
  ID: string;
  PaymentNo: string;
  Amount: string;
  Status: string;
  GLEntryID: string;
}

/** One AR invoice line. */
export interface ARLine {
  account_code: string;
  description: string;
  qty: string;
  unit_price: string;
  /** Tax code from the tax module, e.g. GST5. Omit for no tax. */
  tax_code_id?: string;
}

/** One AP bill line. */
export interface APLine {
  account_code: string;
  description: string;
  qty: string;
  unit_price: string;
  /** Tax code from the tax module, e.g. GST5 or PST7_BC. Omit for no tax. */
  tax_code_id?: string;
}

/** One AR invoice in the list. */
export interface InvoiceListItem {
  id: string;
  invoice_no: string;
  contact_id: string;
  /** Customer name resolved from parties ("" when none was set). */
  contact_name: string;
  currency: string;
  issue_date: string;
  due_date: string;
  /** posted (nothing settled) | partial | paid | void */
  status: string;
  total: string;
  amount_paid: string;
  balance: string;
}

/** One AR receipt in the list. */
export interface ReceiptListItem {
  id: string;
  payment_no: string;
  contact_id: string;
  /** Customer name resolved from parties ("" when none was set). */
  contact_name: string;
  currency: string;
  payment_date: string;
  status: string;
  amount: string;
  /** Applied to invoices. */
  allocated: string;
  /** Not yet applied: a customer credit. */
  unallocated: string;
}

/** One AP bill in the list. */
export interface BillListItem {
  id: string;
  bill_no: string;
  /** The vendor's own invoice number. */
  vendor_ref?: string;
  vendor_id: string;
  /** Vendor name resolved from parties ("" when none was set). */
  vendor_name: string;
  currency: string;
  bill_date: string;
  due_date: string;
  /** posted (nothing settled) | partial | paid | void */
  status: string;
  total: string;
  amount_paid: string;
  balance: string;
}

/** One AP payment in the list. */
export interface PaymentListItem {
  id: string;
  payment_no: string;
  vendor_id: string;
  /** Vendor name resolved from parties ("" when none was set). */
  vendor_name: string;
  currency: string;
  payment_date: string;
  status: string;
  amount: string;
  /** Applied to bills. */
  allocated: string;
  /** Not yet applied: a vendor prepayment. */
  unallocated: string;
}

/** One allocation (核销) of a receipt/payment to an invoice/bill. */
export interface Allocation {
  id: string;
  payment_id: string;
  payment_no: string;
  doc_id: string;
  doc_no: string;
  doc_date: string;
  amount: string;
  created_at: string;
}

// ── Parties (customers / vendors) ─────────────────────────────────────────────

/** A customer (AR), vendor (AP) or both. */
export interface Party {
  id: string;
  type: 'customer' | 'vendor' | 'both';
  name: string;
  email: string;
  phone: string;
  address: string;
  tax_reg_no: string;
  currency: string;
  is_active: boolean;
  notes: string;
  /** Days until an invoice is due; null when not set. */
  payment_terms_days?: number | null;
  /** Tax code new document lines start with ("" = none). */
  default_tax_code?: string;
  version: number;
}

/** Wire input for creating/editing a party. */
export interface PartyInput {
  type: 'customer' | 'vendor' | 'both';
  name: string;
  email: string;
  phone: string;
  address: string;
  tax_reg_no: string;
  currency: string;
  notes: string;
  default_tax_code?: string;
  /** The version the edit started from. */
  version?: number;
}

// ── Bank ──────────────────────────────────────────────────────────────────────

/** A bank account. Balance is opening + posted transactions. */
export interface BankAccount {
  id: string;
  name: string;
  account_number: string;
  currency: string;
  gl_entry_id: string;
  is_active: boolean;
  opening_balance: string;
  balance: string;
  /** Code of the bank's own GL account (1010, 1011, … / cards 2010, …). */
  gl_code: string;
  /** bank, or credit_card (a liability: balance < 0 while money is owed). */
  kind: 'bank' | 'credit_card';
  credit_limit: string;
  /** Day of the month the card statement is cut; 0 = not set. */
  statement_day: number;
  version: number;
}

/** A bank reconciliation (银行对账) with its running totals. */
export interface Reconciliation {
  id: string;
  account_id: string;
  statement_date: string;
  statement_balance: string;
  /** Previous statement's ending balance. */
  opening_balance: string;
  status: 'draft' | 'completed';
  cleared_deposits: string;
  /** Positive number. */
  cleared_withdrawals: string;
  cleared_count: number;
  cleared_balance: string;
  /** Bank statement adjustments already applied, not yet in the books. */
  service_charge: string;
  service_charge_account: string;
  interest_earned: string;
  interest_account: string;
  /** cleared - service charge + interest earned. */
  adjusted_balance: string;
  /** statement - adjusted balance; must be 0 to complete. */
  difference: string;
  completed_at: string;
}

/** Input for starting / updating a reconciliation (statement adjustments). */
export interface ReconciliationInput {
  statement_date: string;
  statement_balance: string;
  service_charge?: string;
  service_charge_account?: string;
  interest_earned?: string;
  interest_account?: string;
}

/** A ledger line on the bank's GL account. */
export interface RecLine {
  line_id: string;
  entry_id: string;
  entry_no: number;
  fiscal_year: number;
  date: string;
  memo: string;
  source: string;
  /** Signed: + deposit, - withdrawal. */
  amount: string;
  cleared: boolean;
  cheque_no: string;
}

/**
 * A reconciliation with its lines: `lines` are cleared by it; `outstanding`
 * were not cleared as of its statement date (for a draft: the tickable ones).
 */
export interface RecReport extends Reconciliation {
  lines: RecLine[];
  outstanding: RecLine[];
  outstanding_deposits: string;
  outstanding_withdrawals: string;
  /** Ledger balance at the statement date. */
  book_balance: string;
}

/** A bank transaction. amount is signed: + deposit, - withdrawal. */
export interface BankTransaction {
  id: string;
  account_id: string;
  date: string;
  description: string;
  amount: string;
  status: string;
  gl_entry_id: string;
  tax_code?: string;
  /** entry (deposit / withdrawal), transfer, or deposit (a bank deposit of undeposited receipts). */
  kind?: 'entry' | 'transfer' | 'deposit';
  /** Our number: BNK-, TRF- or DEP-000001. */
  doc_no: string;
  reference?: string;
  /** Transfers: the receiving account and amount; fx_amount is the base exchange difference (+ gain). */
  to_account_id?: string;
  to_amount?: string;
  fx_amount?: string;
  lines?: BankSplitLine[];
  /** The request had been recorded before; this is what it made then. */
  replayed?: boolean;
}

/** One counter line of a split bank transaction: amount signed (+ in, - out), tax included. */
export interface BankSplitLine {
  account: string;
  amount: string;
  tax_code?: string;
  memo?: string;
}

/** A receipt waiting in undeposited funds. */
export interface UndepositedItem {
  line_id: string;
  entry_id: string;
  entry_no: number;
  fiscal_year: number;
  date: string;
  source: string;
  memo: string;
  party: string;
  currency: string;
  amount: string;
  base_amount: string;
}

/** One line of a bank account's register: any ledger line on its GL account. */
export interface RegisterLine {
  line_id: string;
  entry_id: string;
  entry_no: number;
  fiscal_year: number;
  date: string;
  /** Posting module: bank, ar, ap, payroll… ("" for a journal entry). */
  source: string;
  source_id: string;
  entry_type: string;
  memo: string;
  party: string;
  deposit: string;
  withdrawal: string;
  /** Running balance after this line. */
  balance: string;
  /** "R" reconciled, "C" ticked in the reconciliation in progress, "" open. */
  cleared: string;
  /** The bank transaction behind the line, if any. */
  tx_id: string;
  tx_status: string;
  tx_kind: '' | 'entry' | 'transfer' | 'deposit';
  /** The bank transaction's own number, e.g. DEP-000001. */
  doc_no: string;
  cheque_no: string;
}

// ── Chart of accounts ──────────────────────────────────────────────────────────

/**
 * One account of the chart. Debit / credit / balance are cumulative for a
 * balance-sheet account and the current fiscal year (closing entries
 * excluded) for an income or expense account. roles lists the system roles
 * the account holds (default_cash, sales_tax, …).
 */
export interface ChartAccount {
  id: string;
  code: string;
  name: string;
  type: 'asset' | 'liability' | 'equity' | 'income' | 'expense';
  currency: string;
  is_postable: boolean;
  control_module: string;
  is_active: boolean;
  debit: string;
  credit: string;
  balance: string;
  roles?: string[];
  /** Where the reports place the account (glapi.ReportGroups). */
  report_group: ReportGroup;
  /** The parent's code for a sub-account, "" otherwise. */
  parent_code: string;
  version: number;
}

/** Report groups, per account type, in statement order. */
export const REPORT_GROUPS: Record<ChartAccount['type'], ReportGroup[]> = {
  asset: ['cash', 'receivable', 'current_asset', 'fixed_asset', 'other_asset'],
  liability: ['payable', 'credit_card', 'current_liability', 'long_term_liability'],
  equity: ['equity'],
  income: ['income', 'other_income'],
  expense: ['cogs', 'expense', 'other_expense'],
};

export type ReportGroup =
  | 'cash' | 'receivable' | 'current_asset' | 'fixed_asset' | 'other_asset'
  | 'payable' | 'credit_card' | 'current_liability' | 'long_term_liability'
  | 'equity' | 'income' | 'other_income' | 'cogs' | 'expense' | 'other_expense';

/** A statement line (modules/accounting/reporting/statements.go). */
export interface StatementNode {
  kind: 'section' | 'account' | 'computed' | 'summary';
  key?: string;
  code?: string;
  name?: string;
  inactive?: boolean;
  /** The line's own amounts, one per column, natural side. */
  amounts?: string[];
  /** Section / parent account: the total with its children. */
  total?: string[];
  children?: StatementNode[];
}

export interface StatementColumn {
  from?: string;
  to?: string;
  label?: string;
}

export interface Statement {
  kind: 'profit_loss' | 'balance_sheet' | 'trial_balance';
  columns: StatementColumn[];
  rows: StatementNode[];
  /** Per column: what keeps it from balancing ("0" when it ties out). */
  difference?: string[];
}

/** One posted line of an account (GET …/reporting/accounts/{code}/ledger). */
export interface LedgerLine {
  EntryID: string;
  EntryDate: string;
  FiscalYear: number;
  EntryNo: number;
  EntryType: string;
  Memo: string;
  SourceModule: string;
  SourceID: string;
  Currency: string;
  Debit: string;
  Credit: string;
  BaseDebit: string;
  BaseCredit: string;
  Balance: string;
}

export interface AccountLedger {
  Account: { Code: string; Name: string; Type: ChartAccount['type']; Group: ReportGroup; ParentCode: string; IsActive: boolean };
  Currency: string;
  Range: { From: string; To: string };
  Opening: string;
  Lines: LedgerLine[];
  Closing: string;
  Debit: string;
  Credit: string;
}

/** A system account role and the account that holds it. */
export interface AccountRole {
  role: string;
  type: ChartAccount['type'];
  /** Whether an admin may move the role to another account. */
  editable: boolean;
  code: string;
  /** Empty when no account has the code yet. */
  name: string;
}

/** Wire input for creating / updating an account. */
export interface ChartInput {
  code: string;
  name: string;
  type: ChartAccount['type'];
  currency: string;
  is_postable: boolean;
  /** "" keeps the current group (inferred for a new account). */
  report_group?: ReportGroup | '';
  /** "" for a top-level account. */
  parent_code?: string;
  /** The version the edit started from. */
  version?: number;
}

// ── Accounting periods ─────────────────────────────────────────────────────────

/** One accounting period with its lifecycle status. */
export interface PeriodInfo {
  id: string;
  fiscal_year: number;
  period_no: number;
  start_date: string;
  end_date: string;
  status: 'open' | 'locked' | 'closed';
}

// ── Year-end close ─────────────────────────────────────────────────────────────

/** One closing row: an income/expense account and its net balance to zero out. */
export interface YearEndLine {
  account_code: string;
  account_name: string;
  type: 'income' | 'expense';
  net: string;
}

/** What the year-end close reads before posting. */
export interface YearEndData {
  fiscal_year: number;
  lines: YearEndLine[];
  retained_code: string;
  retained_name: string;
}

// ── Payroll ─────────────────────────────────────────────────────────────────

export interface PayrollSettings {
  wages_expense_account: string;
  employer_expense_account: string;
  remittance_payable_account: string;
  net_pay_payable_account: string;
  tips_payable_account: string;
  reimbursement_account: string;
  vacation_payable_account: string;
  vacation_expense_account: string;
  deductions_payable_account: string;
  advances_account: string;
  version: number;
  /** CRA T4127 editions the calculator ships. */
  editions: string[];
  earning_types: EarningType[];
  deduction_types: DeductionType[];
  /** False when the server has no key to encrypt SINs with. */
  sin_ready: boolean;
}

export interface EarningType {
  code: string;
  /** Entered as hours × rate; the default rate is multiplier × the hourly rate. */
  hourly: boolean;
  multiplier: string;
  tax: 'periodic' | 'bonus' | 'none';
  post: 'wages' | 'tips' | 'reimbursement';
  already_paid: boolean;
  /** Vacation pay is a percentage of these. */
  vacationable: boolean;
}

/** A deduction other than CPP, EI and income tax. */
export interface DeductionType {
  code: string;
  /** Lowers the income that tax is withheld on. */
  pre_tax: boolean;
  /** Repays an advance; the others are owed to someone else. */
  advance: boolean;
}

export interface RecurringDeduction {
  id?: string;
  type: string;
  /** Either an amount or a percentage of pay without tips; the other is 0. */
  amount: string;
  percent: string;
  /** Stops once this much was taken; 0 = no end. */
  limit_total: string;
  memo: string;
  taken?: string;
}

export interface Deduction {
  type: string;
  amount: string;
  /** More than amount when the pay was too small to take it all. */
  wanted: string;
  memo: string;
  recurring_id: string;
  /** Follows the employee's recurring deduction. */
  auto: boolean;
}

export interface Earning {
  type: string;
  hours: string;
  rate: string;
  amount: string;
  memo: string;
  /** "" = typed in; the others are computed with the run. */
  source: '' | 'days' | 'vacation';
}

export type VacationMethod = 'none' | 'each_pay' | 'accrue';

export type PaymentMethod = 'cheque' | 'transfer' | 'cash';

export interface YTDOpening {
  tax_year: number;
  gross: string;
  pensionable: string;
  insurable: string;
  cpp: string;
  cpp2: string;
  ei: string;
  federal_tax: string;
  provincial_tax: string;
}

export interface Employee {
  id: string;
  employee_no: string;
  first_name: string;
  last_name: string;
  email: string;
  province: string;
  pay_frequency: number;
  pay_type: 'salary' | 'hourly';
  annual_salary: string;
  hourly_rate: string;
  default_hours: string;
  /** TD1 claim amount; null = not filed (CRA basic amount). */
  federal_claim: string | null;
  provincial_claim: string | null;
  ontario_dependants: number;
  cpp_exempt: boolean;
  ei_exempt: boolean;
  hire_date: string;
  termination_date: string;
  status: 'active' | 'terminated';
  version: number;
  birth_date: string;
  job_title: string;
  address_line: string;
  city: string;
  address_region: string;
  postal_code: string;
  /** T4 box 45, 1–5. */
  dental_code: number | null;
  payment_method: PaymentMethod;
  /** Write-only: a new SIN to store. */
  sin?: string;
  /** Last three digits of the stored SIN; "" = none on file. */
  sin_last3: string;
  sin_expiry: string;
  vacation_method: VacationMethod;
  vacation_rate: string;
  vacation_opening: string;
  /** Split hours entered by day into regular and overtime (BC). */
  auto_overtime: boolean;
  /** Only when one employee is read; null in the list. */
  deductions?: RecurringDeduction[] | null;
  ytd_openings?: YTDOpening[];
}

export interface PayLine {
  id: string;
  employee_id: string;
  employee_no: string;
  employee_name: string;
  province: string;
  pay_type: 'salary' | 'hourly';
  hourly_rate: string;
  earnings?: Earning[];
  hours: string;
  /** Every taxable earning, tips included. */
  gross: string;
  bonus: string;
  tips: string;
  /** Part of gross already handed over in cash; not in net. */
  tips_paid: string;
  non_taxable: string;
  cpp: string;
  cpp2: string;
  ei: string;
  federal_tax: string;
  provincial_tax: string;
  net: string;
  employer_cpp: string;
  employer_cpp2: string;
  employer_ei: string;
  edition: string;
  payment_method: PaymentMethod;
  payment_ref: string;
  deductions?: Deduction[];
  other_deductions: string;
  days?: { date: string; hours: string }[];
  vacation_method: VacationMethod;
  vacation_accrued: string;
  vacation_used: string;
  /** Vacation pay owed after this pay. */
  vacation_balance: string;
  termination_date: string;
  /** The last finalized pay of the same kind. */
  previous?: { pay_date: string; hours: string; gross: string; net: string };
}

export interface PayRunTotals {
  employees: number;
  hours: string;
  gross: string;
  tips: string;
  tips_paid: string;
  non_taxable: string;
  /** CPP, EI and income tax. */
  employee_deductions: string;
  other_deductions: string;
  /** Part of other_deductions owed to others (all but advances). */
  withheld: string;
  vacation_accrued: string;
  vacation_used: string;
  net: string;
  employer_cost: string;
  remittance: string;
}

export interface PayRun {
  id: string;
  run_type: 'regular' | 'off_cycle';
  pay_frequency: number;
  period_start: string;
  period_end: string;
  pay_date: string;
  memo: string;
  status: 'draft' | 'finalized' | 'void';
  /** PR-2026-001, given when the run is first finalized; "" before. */
  run_no: string;
  gl_entry_id: string;
  finalized_at: string;
  version: number;
  totals: PayRunTotals;
  lines?: PayLine[];
  /** Bank account (GL code) the cheques are written on; "" when their numbers are not registered. */
  cheque_account: string;
  next_cheque_no?: string;
}

export interface PayStub {
  line: PayLine;
  job_title: string;
  address: string;
  ytd: {
    gross: string;
    cpp: string;
    cpp2: string;
    ei: string;
    federal_tax: string;
    provincial_tax: string;
    earnings: Record<string, string>;
    deductions: Record<string, string>;
  };
}

export interface PayStubs {
  company_name: string;
  company_address: string;
  run: PayRun;
  stubs: PayStub[];
}

// ── Payroll filings (CRA and Service Canada) ────────────────────────────────

/** Something wrong with, or worth checking on, a filing; worded from its code. */
export interface FilingIssue { level: 'error' | 'warning'; code: string; detail?: string }

export interface FilingDetails {
  legal_name: string;
  payroll_account: string;
  remitter_type: 'quarterly' | 'regular' | 'threshold1' | 'threshold2';
  address_line: string;
  city: string;
  region: string;
  postal_code: string;
  contact_first: string;
  contact_last: string;
  contact_phone: string;
  contact_ext: string;
  contact_email: string;
  rpp_number: string;
  version: number;
}

export interface Remittance { id: string; period_end: string; paid_on: string; amount: string; reference: string }

export interface RemittancePeriod {
  start: string;
  end: string;
  due: string;
  gross: string;
  employees: number;
  cpp: string;
  ei: string;
  tax: string;
  total: string;
  paid: string;
  payments: Remittance[];
}

export interface Remittances {
  year: number;
  remitter_type: FilingDetails['remitter_type'];
  periods: RemittancePeriod[];
  account: string;
  balance: string;
}

export interface T4Adjustment { box: string; amount: string }

export interface T4Slip {
  employee_id: string;
  employee_no: string;
  first_name: string;
  last_name: string;
  address_line: string;
  city: string;
  region: string;
  postal_code: string;
  sin_last3: string;
  sin?: string;
  province: string;
  cpp_exempt: boolean;
  ei_exempt: boolean;
  dental_code: number;
  income: string;
  cpp: string;
  cpp2: string;
  ei: string;
  rpp: string;
  tax: string;
  insurable: string;
  pensionable: string;
  union_dues: string;
  donations: string;
  rpp_number: string;
  pension_adj: string;
  other: { code: string; amount: string }[];
  status: 'new' | 'filed' | 'changed' | 'removed';
  issues: FilingIssue[];
  adjustments: T4Adjustment[] | null;
}

export interface T4Totals {
  slips: number;
  income: string;
  cpp: string;
  cpp2: string;
  ei: string;
  rpp: string;
  tax: string;
  pension_adj: string;
  employer_cpp: string;
  employer_cpp2: string;
  employer_ei: string;
  total: string;
  remitted: string;
}

export interface T4Filing {
  id: string;
  kind: 'original' | 'amended';
  status: 'prepared' | 'filed';
  note: string;
  filed_on: string;
  confirmation: string;
  created_at: string;
  totals: T4Totals;
  cancelled: number;
}

export interface T4Return {
  year: number;
  due: string;
  slips: T4Slip[];
  totals: T4Totals;
  issues: FilingIssue[] | null;
  filings: T4Filing[];
  boxes: string[];
  no_slip: string[];
  employer: string;
  mandatory: boolean;
}

/** Another payroll system's figures; a box that was not typed in is absent. */
export interface T4Comparison {
  year: number;
  source: string;
  summary: Record<string, string>;
  slips: { employee_id: string; province: string; name: string; boxes: Record<string, string> }[];
  version: number;
}

export interface T4Print { year: number; employer: string; slips: T4Slip[] }

export interface ROESummary {
  id: string;
  employee_id: string;
  employee_name: string;
  status: 'draft' | 'issued';
  serial_no: string;
  last_day: string;
  reason: string;
  due: string;
}

export interface ROEPeriod { end: string; amount: string; hours: string; known: boolean }
export interface ROEAmount { code: string; start: string; end: string; amount: string }

export interface ROE {
  id: string;
  employee_id: string;
  employee_no: string;
  employee_name: string;
  status: 'draft' | 'issued';
  serial_no: string;
  version: number;
  amends: string;
  period_type: string;
  first_day: string;
  last_day: string;
  period_end: string;
  occupation: string;
  recall: 'Y' | 'N' | 'U';
  recall_date: string;
  periods: ROEPeriod[];
  reason: string;
  vacation_code: string;
  vacation_amount: string;
  vacation_start: string;
  vacation_end: string;
  holidays: ROEAmount[];
  other: ROEAmount[];
  comments: string;
  total_hours: number;
  block_15b: string;
  issues: FilingIssue[];
}

// ── Server status and backups (system administrators) ───────────────────────

/** In bytes, unless said otherwise. */
export interface Usage { used: number; total: number }

export interface ServerStatus {
  version: string;
  started_at: string;
  /** A null part could not be read on this system. */
  host: {
    name: string; os: string; cores: number; cpu: number | null; load: [string, string, string] | null;
    memory: Usage | null; swap: Usage | null; disk: Usage | null; uptime: number; app_memory: number;
  };
  database: {
    version: string; size: number; connections: number; max_connections: number; started_at: string;
    tables: { name: string; size: number }[];
  };
  attachments: { files: number; size: number };
}

export interface Backups {
  /** False when the server has no backup folder or role configured. */
  enabled: boolean;
  running: boolean;
  keep: number;
  dir: string;
  /** Why the latest attempt failed, or ''. */
  error: string;
  error_at: string | null;
  files: { name: string; kind: 'auto' | 'manual'; at: string; size: number }[];
  /** Copies of the uploaded files, kept beside the backups. */
  uploads: { files: number; size: number };
}

/** The newest rate of an enabled currency; empty strings when there is none. */
export interface CurrencyRateStatus { currency: string; rate: string; date: string; source: string; previous: string }

/** GET /fx/status. */
export interface RatesStatus { base: string; source: string; currencies: CurrencyRateStatus[] }

export interface DayRate { date: string; rate: string; source: string; recorded_at: string }
