// api.ts — thin fetch wrapper around the Go backend.
//
// The backend sets an HttpOnly, SameSite=Lax cookie ("session"); the browser
// sends it automatically on same-origin requests. In dev, Vite proxies /api to
// the backend, so requests stay same-origin and the cookie flows.
import type {
  ApiError,
  AccountDetail,
  Allocation,
  BalanceRow,
  BankAccount,
  BankTransaction,
  RecReport,
  Reconciliation,
  ReconciliationInput,
  ChartAccount,
  ChartInput,
  Company,
  CreateEntryRequest,
  Party,
  PartyInput,
  PeriodInfo,
  PostedEntry,
  Employee,
  PayRun,
  PayrollSettings,
  YTDOpening,
} from './types';

const BASE = '/api';

/** Readable text for authorization errors from the server's company guard. */
function friendlyError(body: Partial<ApiError>): string {
  const zh = (document.documentElement.lang || 'zh') !== 'en';
  switch (body.code) {
    case 'auth.insufficient_role': {
      const role = /requires the (\w+) role/.exec(body.message ?? '')?.[1] ?? '';
      const names: Record<string, [string, string]> = {
        accountant: ['会计', 'accountant'], admin: ['管理员', 'admin'], owner: ['所有者', 'owner'],
      };
      const n = names[role];
      return zh
        ? `权限不足：此操作需要「${n ? n[0] : role}」或更高角色`
        : `Not allowed: this action needs the ${n ? n[1] : role} role or higher`;
    }
    case 'company.forbidden':
      return zh ? '你不是该账套的成员' : 'You are not a member of this company';
    case 'company.base_currency_locked':
      return zh
        ? '已有记账凭证，本位币不能再修改'
        : 'The base currency cannot be changed once journal entries have been posted';
    case 'company.fiscal_year_start_locked':
      return zh
        ? '已有凭证或已锁定/结账的期间，财年起始日不能再修改'
        : 'The fiscal year start cannot be changed once entries exist or a period is locked or closed';
    case 'auth.required':
      return zh ? '登录已失效，请重新登录' : 'Session expired, please log in again';
    case 'gl.period_overlap':
      return zh
        ? '该财年的日期与已有期间重叠（可能改过财年起始日），未创建任何期间'
        : 'That fiscal year overlaps existing periods (was the fiscal year start changed?); nothing was created';
    default: {
      const pr = /^payroll\.(\w+\.\w+)$/.exec(body.code ?? '')?.[1];
      const pmsg = pr ? PAYROLL_ERRORS[pr] : undefined;
      if (pmsg) return `${zh ? pmsg[0] : pmsg[1]}${body.message ? ` (${body.message})` : ''}`;
      const recon = /^bank\.recon\.(\w+)$/.exec(body.code ?? '')?.[1];
      const rmsg = recon ? RECON_ERRORS[recon] : undefined;
      if (rmsg) return `${zh ? rmsg[0] : rmsg[1]}${body.message ? ` (${body.message})` : ''}`;
      const rule = /^a[rp]\.alloc\.(\w+)$/.exec(body.code ?? '')?.[1];
      const msg = rule ? ALLOC_ERRORS[rule] : undefined;
      if (!msg) return '';
      // Keep the server's specifics (document numbers, amounts) after the summary.
      return `${zh ? msg[0] : msg[1]}${body.message ? ` (${body.message})` : ''}`;
    }
  }
}

const RECON_ERRORS: Record<string, [string, string]> = {
  draft_exists: ['该账户已有进行中的对账，请先完成或放弃', 'A reconciliation is already in progress for this account'],
  date_not_after_last: ['对账单日期必须晚于上次已完成对账的日期', 'The statement date must be after the last reconciled statement'],
  bad_date: ['请填写对账单日期', 'Enter the statement date'],
  bad_balance: ['对账单余额格式不正确', 'Invalid statement balance'],
  not_balanced: ['差额不为 0，不能完成对账', 'The difference is not zero'],
  line_not_available: ['有分录不能勾选：不属于该账户、日期晚于对账单，或已在其他对账中勾选', 'Some lines cannot be ticked: not on this account, dated after the statement, or already reconciled'],
  cleared_after_statement: ['有已勾选分录的日期晚于对账单日期', 'Some ticked lines are dated after the statement date'],
  not_draft: ['该对账已完成，不能修改', 'This reconciliation is completed'],
  not_completed: ['只有已完成的对账可以撤销', 'Only a completed reconciliation can be reopened'],
  not_latest: ['只能撤销最近一次已完成的对账', 'Only the most recent reconciliation can be reopened'],
  not_found: ['对账记录不存在', 'Reconciliation not found'],
  account_not_found: ['银行账户不存在', 'Bank account not found'],
  bad_adjustment: ['手续费或利息金额不正确（不能为负数）', 'Invalid service charge or interest amount (must not be negative)'],
  adjustment_account_required: ['填了手续费或利息，就要选择对应的科目', 'Choose an account for the service charge / interest'],
  adjustment_account_not_found: ['手续费或利息科目不存在', 'Service charge / interest account not found'],
  bad_adjustment_account: ['手续费须选可过账的费用科目，利息须选可过账的收入科目', 'Service charge needs a postable expense account; interest a postable income account'],
  adjustment_post_failed: ['手续费或利息过账失败（对账单日期所在期间可能已锁定或结账）', 'Could not post the service charge / interest (is the statement period locked or closed?)'],
  adjustment_reverse_failed: ['撤销失败：无法冲销手续费或利息分录（对账单日期所在期间可能已锁定或结账）', 'Could not reverse the service charge / interest (is the statement period locked or closed?)'],
};

const PAYROLL_ERRORS: Record<string, [string, string]> = {
  'employee.quebec_unsupported': ['暂不支持魁北克省工资（QPP、QPIP、魁省所得税）', 'Quebec payroll is not supported'],
  'employee.duplicate_number': ['员工编号已存在', 'Employee number already used'],
  'employee.version_conflict': ['员工资料已被他人修改，请刷新后重试', 'The employee was changed by someone else; reload'],
  'employee.bad_salary': ['月薪/年薪制员工需填写大于 0 的年薪', 'A salaried employee needs a positive annual salary'],
  'employee.bad_rate': ['时薪制员工需填写大于 0 的时薪', 'An hourly employee needs a positive hourly rate'],
  'employee.name_required': ['请填写名和姓', 'Enter first and last name'],
  'employee.number_required': ['请填写员工编号', 'Enter the employee number'],
  'employee.bad_hire_date': ['入职日期格式不正确', 'Invalid hire date'],
  'employee.bad_termination_date': ['离职日期格式不正确或早于入职日期', 'Invalid termination date'],
  'run.no_rates': ['没有该发薪日所在年份的 CRA 扣缴表', 'No CRA payroll tables for that pay date'],
  'run.not_draft': ['工资单已定稿，需先撤销定稿才能修改', 'The pay run is finalized; reopen it first'],
  'run.out_of_order': ['已有更晚发薪日的工资单定稿，请按发薪日顺序定稿', 'A later pay run is already finalized; finalize in pay-date order'],
  'run.not_latest': ['只能撤销最近一次定稿的工资单', 'Only the most recently finalized pay run can be reopened'],
  'run.empty': ['工资单没有可发放的工资', 'The pay run has nothing to pay'],
  'run.post_failed': ['过账失败（发薪日所在期间可能已锁定或结账）', 'Could not post to the ledger (is the pay-date period locked or closed?)'],
  'run.reverse_failed': ['冲销失败（发薪日所在期间可能已锁定或结账）', 'Could not reverse the ledger entry (is the pay-date period locked or closed?)'],
  'run.currency': ['工资以 CAD 过账，本账套本位币不是 CAD', 'Payroll posts in CAD; the company base currency is not CAD'],
  'run.frequency_mismatch': ['该员工的发薪频率与本工资单不同', 'The employee is on a different pay frequency'],
  'run.duplicate_employee': ['该员工已在本工资单中', 'The employee is already in this pay run'],
  'run.negative_net': ['扣款超过应发工资', 'Deductions exceed gross pay'],
  'run.calc_failed': ['计算失败', 'Calculation failed'],
  'ytd.locked': ['该年度已有定稿工资单，期初累计不能再修改', 'A pay run of that year is finalized; the opening YTD is locked'],
  'settings.bad_account': ['科目须为可过账、启用、非控制科目，且类型正确（费用/负债）', 'Accounts must be active, postable, non-control, of the right type'],
  'settings.account_not_found': ['科目不存在', 'Account not found'],
  'settings.version_conflict': ['设置已被他人修改，请刷新后重试', 'Settings were changed by someone else; reload'],
};

const ALLOC_ERRORS: Record<string, [string, string]> = {
  party_mismatch: ['核销失败：单据与收付款不属于同一客户/供应商', 'Allocation failed: the document belongs to a different customer/vendor'],
  currency_mismatch: ['核销失败：币种不一致', 'Allocation failed: currencies differ'],
  exceeds_balance: ['核销金额超过单据未结余额', 'Amount exceeds the document\'s open balance'],
  exceeds_unallocated: ['核销金额超过收付款的未核销金额', 'Amount exceeds the unallocated amount of the payment'],
  bad_amount: ['核销金额必须大于 0', 'Allocation amount must be greater than 0'],
  doc_not_open: ['单据不是可核销状态', 'The document cannot be settled in its current status'],
  payment_not_open: ['收付款不是可核销状态', 'The payment cannot be allocated in its current status'],
  not_found: ['核销记录不存在（可能已被撤销）', 'Allocation not found (already removed?)'],
  doc_not_found: ['单据不存在', 'Document not found'],
  payment_not_found: ['收付款不存在', 'Payment not found'],
  empty: ['请至少填写一笔核销金额', 'Enter at least one amount to allocate'],
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    credentials: 'same-origin',
    ...init,
  });
  if (!res.ok) {
    let body: Partial<ApiError> = {};
    try {
      body = await res.json();
    } catch {
      // non-JSON error
    }
    // Session expired or revoked (e.g. user deactivated): reload so the app
    // shows the login screen. /me and login handle their own 401s.
    if (res.status === 401 && path !== '/me' && path !== '/auth/login') {
      window.location.assign('/');
    }
    throw new Error(friendlyError(body) || body.message || `请求失败 (${res.status})`);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

/** GET /api/setup — whether the instance needs first-run bootstrap. */
export async function needsSetup(): Promise<{ needs_setup: boolean }> {
  return request('/setup');
}

/** POST /api/setup — create the first administrator account (one-time). */
export async function createSetup(body: {
  email: string;
  password: string;
  company_name: string;
  base_currency: string;
}): Promise<{ UserID: string; OrgID: string; CompanyID: string; Email: string }> {
  return request('/setup', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** POST /api/auth/login — sets the session cookie. */
export async function login(email: string, password: string): Promise<{ expires: number }> {
  return request('/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  });
}

/** POST /api/auth/logout — clears the session cookie. */
export async function logout(): Promise<void> {
  await request('/auth/logout', { method: 'POST' });
}

/** GET /api/me — current user id and whether they are a system administrator. */
export async function me(): Promise<{ user_id: string; is_sysadmin: boolean }> {
  return request('/me');
}

/** GET /api/me/companies — companies the user can access. */
export async function myCompanies(scope?: 'mine'): Promise<{ companies: Company[] }> {
  // Regular users are always scoped to their own companies server-side;
  // sysadmins get all companies by default and pass scope='mine' for the
  // "My books" tab.
  return request(scope === 'mine' ? '/me/companies?scope=mine' : '/me/companies');
}

/** POST /api/c/{companyID}/gl/journal-entries — post a balanced entry. */
export async function postEntry(
  companyID: string,
  entry: CreateEntryRequest,
): Promise<PostedEntry> {
  return request(`/c/${companyID}/gl/journal-entries`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(entry),
  });
}

/** POST /api/c/{companyID}/gl/journal-entries/{id}/reverse — reverse an entry. */
export async function reverseEntry(
  companyID: string,
  entryID: string,
  body: { reverse_date: string; reason: string; idempotency_key: string },
): Promise<PostedEntry> {
  return request(`/c/${companyID}/gl/journal-entries/${entryID}/reverse`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** GET /api/c/{companyID}/reporting/trial-balance?fiscal_year=YYYY */
export async function trialBalance(companyID: string, fiscalYear: number): Promise<BalanceRow[]> {
  const r = await request<BalanceRow[]>(`/c/${companyID}/reporting/trial-balance?fiscal_year=${fiscalYear}`);
  return r;
}

/** GET /api/c/{companyID}/reporting/balance-sheet?fiscal_year=YYYY */
export async function balanceSheet(companyID: string, fiscalYear: number): Promise<BalanceRow[]> {
  return request(`/c/${companyID}/reporting/balance-sheet?fiscal_year=${fiscalYear}`);
}

/** GET /api/c/{companyID}/reporting/income-statement?fiscal_year=YYYY */
export async function incomeStatement(companyID: string, fiscalYear: number): Promise<BalanceRow[]> {
  return request(`/c/${companyID}/reporting/income-statement?fiscal_year=${fiscalYear}`);
}

/** GET /api/c/{companyID}/reporting/accounts/{code}/detail */
export async function accountDetail(companyID: string, code: string): Promise<AccountDetail> {
  return request(`/c/${companyID}/reporting/accounts/${encodeURIComponent(code)}/detail`);
}

// ── AR / AP ──────────────────────────────────────────────────────────────────

export interface ARLine {
  account_code: string;
  description: string;
  qty: string;
  unit_price: string;
}

export interface APLine {
  account_code: string;
  description: string;
  qty: string;
  unit_price: string;
}

export interface ARInvoiceResult {
  ID: string;
  InvoiceNo: string;
  Total: string;
  Status: string;
  GLEntryID: string;
}

export interface APBillResult {
  ID: string;
  BillNo: string;
  Total: string;
  Status: string;
  GLEntryID: string;
}

export interface ARReceiptResult {
  ID: string;
  PaymentNo: string;
  Amount: string;
  /** How much was applied to invoices. */
  Allocated: string;
  Status: string;
  GLEntryID: string;
}

export interface APPaymentResult {
  ID: string;
  PaymentNo: string;
  Amount: string;
  /** How much was applied to bills. */
  Allocated: string;
  Status: string;
  GLEntryID: string;
}

/** POST /api/c/{companyID}/ar/invoices */
export async function postARInvoice(
  companyID: string,
  body: {
    invoice_no: string;
    /** The customer (a parties row of kind customer/both). Optional. */
    contact_id?: string;
    currency: string;
    issue_date: string;
    due_date?: string;
    idempotency_key: string;
    lines: ARLine[];
  },
): Promise<ARInvoiceResult> {
  return request(`/c/${companyID}/ar/invoices`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** POST /api/c/{companyID}/ar/receipts */
export async function postARReceipt(
  companyID: string,
  body: {
    payment_no: string;
    /** The customer this receipt is from. Optional. */
    contact_id?: string;
    currency: string;
    payment_date: string;
    amount: string;
    /** Apply to this invoice, up to its open balance. */
    invoice_id?: string;
    /** Apply to invoices with explicit amounts (overrides invoice_id). */
    allocations?: AllocationInput[];
    idempotency_key: string;
  },
): Promise<ARReceiptResult> {
  return request(`/c/${companyID}/ar/receipts`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** POST /api/c/{companyID}/ap/bills */
export async function postAPBill(
  companyID: string,
  body: {
    bill_no: string;
    /** The vendor (a parties row of kind vendor/both). Optional. */
    vendor_id?: string;
    currency: string;
    bill_date: string;
    due_date?: string;
    idempotency_key: string;
    lines: APLine[];
  },
): Promise<APBillResult> {
  return request(`/c/${companyID}/ap/bills`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** POST /api/c/{companyID}/ap/payments */
export async function postAPPayment(
  companyID: string,
  body: {
    payment_no: string;
    /** The vendor this payment is to. Optional. */
    vendor_id?: string;
    currency: string;
    payment_date: string;
    amount: string;
    /** Apply to this bill, up to its open balance. */
    bill_id?: string;
    /** Apply to bills with explicit amounts (overrides bill_id). */
    allocations?: AllocationInput[];
    idempotency_key: string;
  },
): Promise<APPaymentResult> {
  return request(`/c/${companyID}/ap/payments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

// ── Allocation (核销) ─────────────────────────────────────────────────────────

export type SettleModule = 'ar' | 'ap';
export interface AllocationInput {
  doc_id: string;
  amount: string;
}

/** GET /api/c/{id}/{ar|ap}/allocations?payment_id=… or ?doc_id=… */
export async function listAllocations(
  companyID: string, mod: SettleModule, by: { payment_id?: string; doc_id?: string },
): Promise<Allocation[]> {
  const q = new URLSearchParams(by as Record<string, string>).toString();
  return (await request<Allocation[]>(`/c/${companyID}/${mod}/allocations?${q}`)) ?? [];
}

/** POST /api/c/{id}/ar/receipts/{pid}/allocations (ap: /payments/…). All or nothing. */
export async function allocate(
  companyID: string, mod: SettleModule, paymentID: string, allocations: AllocationInput[],
): Promise<Allocation[]> {
  const coll = mod === 'ar' ? 'receipts' : 'payments';
  return (await request<Allocation[]>(`/c/${companyID}/${mod}/${coll}/${paymentID}/allocations`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ allocations }),
  })) ?? [];
}

/** DELETE /api/c/{id}/{ar|ap}/allocations/{allocationID} */
export async function unallocate(companyID: string, mod: SettleModule, allocationID: string): Promise<void> {
  await request(`/c/${companyID}/${mod}/allocations/${allocationID}`, { method: 'DELETE' });
}

// ── AR / AP lists ────────────────────────────────────────────────────────────

// The list shapes live in ./types (single source of truth). Import them for
// the function signatures below and re-export so existing imports from
// '../lib/api' keep working.
import type {
  InvoiceListItem,
  ReceiptListItem,
  BillListItem,
  PaymentListItem,
} from './types';

export type {
  InvoiceListItem,
  ReceiptListItem,
  BillListItem,
  PaymentListItem,
};

/** GET /api/c/{companyID}/ar/invoices */
export async function listARInvoices(companyID: string): Promise<InvoiceListItem[]> {
  return request(`/c/${companyID}/ar/invoices`);
}

/** GET /api/c/{companyID}/ar/receipts */
export async function listARReceipts(companyID: string): Promise<ReceiptListItem[]> {
  return request(`/c/${companyID}/ar/receipts`);
}

/** GET /api/c/{companyID}/ap/bills */
export async function listAPBills(companyID: string): Promise<BillListItem[]> {
  return request(`/c/${companyID}/ap/bills`);
}

/** GET /api/c/{companyID}/ap/payments */
export async function listAPPayments(companyID: string): Promise<PaymentListItem[]> {
  return request(`/c/${companyID}/ap/payments`);
}

// ── Tax codes ────────────────────────────────────────────────────────────────

export interface TaxCode {
  code: string;
  name: string;
  tax_type: string;
  jurisdiction: string;
  rate: string;
  recoverable_pct: string;
  creditable_mechanism: string;
  reporting_form: string;
}

/** GET /api/c/{companyID}/tax/codes */
export async function listTaxCodes(companyID: string): Promise<TaxCode[]> {
  return request(`/c/${companyID}/tax/codes`);
}

// ── Administration: users, companies, members ────────────────────────────────

export interface AdminUser {
  ID: string;
  Email: string;
  IsSysadmin: boolean;
  Active: boolean;
}

export interface Member {
  UserID: string;
  Email: string;
  Role: string;
  Active: boolean;
}

export const ROLES = ['owner', 'admin', 'accountant', 'viewer'] as const;

/** GET /api/admin/users (sysadmin) */
export async function listUsers(): Promise<{ users: AdminUser[] }> {
  return request('/admin/users');
}

/** POST /api/admin/users (sysadmin) */
export async function createUser(body: {
  email: string;
  password: string;
  is_sysadmin: boolean;
}): Promise<{ user_id: string }> {
  return request('/admin/users', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** PATCH /api/admin/users/{id} — enable/disable (sysadmin) */
export async function setUserActive(userID: string, active: boolean): Promise<{ ok: boolean }> {
  return request(`/admin/users/${userID}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ active }),
  });
}

/** POST /api/admin/companies (sysadmin) */
export async function createCompany(body: {
  name: string;
  base_currency: string;
}): Promise<Company> {
  return request('/admin/companies', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** GET /api/c/{id}/members (company owner/admin or sysadmin) */
export async function listMembers(
  companyID: string,
): Promise<{ members: Member[]; roles: string[] }> {
  return request(`/c/${companyID}/members`);
}

/** POST /api/c/{id}/members — add a member by email */
export async function addMember(
  companyID: string,
  email: string,
  role: string,
): Promise<{ user_id: string; role: string }> {
  return request(`/c/${companyID}/members`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, role }),
  });
}

/** PATCH /api/c/{id}/members/{uid} — change a member's role */
export async function setMemberRole(
  companyID: string,
  userID: string,
  role: string,
): Promise<{ ok: boolean }> {
  return request(`/c/${companyID}/members/${userID}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ role }),
  });
}

/** DELETE /api/c/{id}/members/{uid} */
export async function removeMember(
  companyID: string,
  userID: string,
): Promise<{ ok: boolean }> {
  return request(`/c/${companyID}/members/${userID}`, { method: 'DELETE' });
}

/** PATCH /api/c/{companyID}/language — switch the account's UI language. */
export async function setCompanyLanguage(
  companyID: string,
  language: 'zh' | 'en',
): Promise<Company> {
  return request(`/c/${companyID}/language`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ language }),
  });
}

/** PATCH /api/c/{companyID}/fiscal-year-start — configure the accounting year start. */
export async function setCompanyFiscalYearStart(
  companyID: string,
  start: string,
): Promise<Company> {
  return request(`/c/${companyID}/fiscal-year-start`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ start }),
  });
}

/** Wire input for the company profile (admin only). */
export interface CompanyProfileInput {
  name: string;
  address: string;
  tax_id: string;
  base_currency: string;
  fiscal_year_start: string;
  allowed_currencies: string[];
}

/** PATCH /api/c/{companyID}/profile — update the whole company profile at once. */
export async function updateCompanyProfile(
  companyID: string,
  input: CompanyProfileInput,
): Promise<Company> {
  return request(`/c/${companyID}/profile`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

// ── Parties (customers / vendors) ─────────────────────────────────────────────

/** GET /api/c/{companyID}/parties?kind=customer|vendor|all */
export async function listParties(
  companyID: string,
  kind: 'customer' | 'vendor' | 'all' = 'all',
): Promise<Party[]> {
  return request(`/c/${companyID}/parties?kind=${kind}`);
}

/** POST /api/c/{companyID}/parties */
export async function createParty(companyID: string, input: PartyInput): Promise<Party> {
  return request(`/c/${companyID}/parties`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

/** PATCH /api/c/{companyID}/parties/{partyID} */
export async function updateParty(
  companyID: string,
  partyID: string,
  input: PartyInput,
): Promise<Party> {
  return request(`/c/${companyID}/parties/${partyID}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

/** DELETE /api/c/{companyID}/parties/{partyID} */
export async function deleteParty(companyID: string, partyID: string): Promise<{ status: string }> {
  return request(`/c/${companyID}/parties/${partyID}`, { method: 'DELETE' });
}

// ── Bank ──────────────────────────────────────────────────────────────────────

/** GET /api/c/{companyID}/bank/accounts */
export async function listBankAccounts(companyID: string): Promise<BankAccount[]> {
  return request(`/c/${companyID}/bank/accounts`);
}

/** POST /api/c/{companyID}/bank/accounts */
export async function createBankAccount(
  companyID: string,
  input: { name: string; account_number: string; currency: string; opening_balance: string },
): Promise<BankAccount> {
  return request(`/c/${companyID}/bank/accounts`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

/** GET /api/c/{companyID}/bank/accounts/{accountID}/transactions */
export async function listBankTransactions(
  companyID: string,
  accountID: string,
): Promise<BankTransaction[]> {
  return request(`/c/${companyID}/bank/accounts/${accountID}/transactions`);
}

/** POST /api/c/{companyID}/bank/transactions */
export async function postBankTransaction(
  companyID: string,
  input: {
    account_id: string;
    date: string;
    description: string;
    amount: string;
    counter_account?: string;
    idempotency_key: string;
  },
): Promise<BankTransaction> {
  return request(`/c/${companyID}/bank/transactions`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

// ── Bank reconciliation (银行对账) ─────────────────────────────────────────────

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  headers: { 'Content-Type': 'application/json' },
  body: body === undefined ? undefined : JSON.stringify(body),
});

/** GET …/bank/accounts/{id}/reconciliations — the draft first, then newest. */
export async function listReconciliations(companyID: string, accountID: string): Promise<Reconciliation[]> {
  return (await request<Reconciliation[]>(`/c/${companyID}/bank/accounts/${accountID}/reconciliations`)) ?? [];
}

/** POST …/bank/accounts/{id}/reconciliations — start reconciling a statement. */
export async function startReconciliation(
  companyID: string, accountID: string, input: ReconciliationInput,
): Promise<Reconciliation> {
  return request(`/c/${companyID}/bank/accounts/${accountID}/reconciliations`, json('POST', input));
}

/** GET …/bank/reconciliations/{id} — totals, cleared and outstanding lines. */
export async function getReconciliation(companyID: string, recID: string): Promise<RecReport> {
  return request(`/c/${companyID}/bank/reconciliations/${recID}`);
}

/** PATCH …/bank/reconciliations/{id} — change a draft's statement date / balance. */
export async function updateReconciliation(
  companyID: string, recID: string, input: ReconciliationInput,
): Promise<Reconciliation> {
  return request(`/c/${companyID}/bank/reconciliations/${recID}`, json('PATCH', input));
}

/** POST …/bank/reconciliations/{id}/clear — tick or untick ledger lines. */
export async function setReconciliationCleared(
  companyID: string, recID: string, lineIDs: string[], cleared: boolean,
): Promise<Reconciliation> {
  return request(`/c/${companyID}/bank/reconciliations/${recID}/clear`, json('POST', { line_ids: lineIDs, cleared }));
}

/** POST …/bank/reconciliations/{id}/complete — only when the difference is 0. */
export async function completeReconciliation(companyID: string, recID: string): Promise<Reconciliation> {
  return request(`/c/${companyID}/bank/reconciliations/${recID}/complete`, json('POST'));
}

/** POST …/bank/reconciliations/{id}/reopen — the latest completed one only. */
export async function reopenReconciliation(companyID: string, recID: string): Promise<Reconciliation> {
  return request(`/c/${companyID}/bank/reconciliations/${recID}/reopen`, json('POST'));
}

/** DELETE …/bank/reconciliations/{id} — discard a draft. */
export async function discardReconciliation(companyID: string, recID: string): Promise<void> {
  await request(`/c/${companyID}/bank/reconciliations/${recID}`, json('DELETE'));
}

// ── Chart of accounts ──────────────────────────────────────────────────────────

/** GET /api/c/{companyID}/gl/accounts — list the chart of accounts. */
export async function listChartAccounts(companyID: string): Promise<ChartAccount[]> {
  return request(`/c/${companyID}/gl/accounts`);
}

/** POST /api/c/{companyID}/gl/accounts — create an account. */
export async function createChartAccount(
  companyID: string,
  input: ChartInput,
): Promise<ChartAccount> {
  return request(`/c/${companyID}/gl/accounts`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

/** PUT /api/c/{companyID}/gl/accounts/{code} — update an account. */
export async function updateChartAccount(
  companyID: string,
  code: string,
  input: ChartInput,
): Promise<ChartAccount> {
  return request(`/c/${companyID}/gl/accounts/${code}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
}

/** DELETE /api/c/{companyID}/gl/accounts/{code} — deactivate an account. */
export async function deactivateChartAccount(
  companyID: string,
  code: string,
): Promise<{ status: string }> {
  return request(`/c/${companyID}/gl/accounts/${code}`, { method: 'DELETE' });
}

// ── Accounting periods ───────────────────────────────────────────────────────

/** GET /api/c/{companyID}/gl/periods — list periods. */
export async function listPeriods(companyID: string): Promise<PeriodInfo[]> {
  return request(`/c/${companyID}/gl/periods`);
}

/** PUT /api/c/{companyID}/gl/periods/{periodID}/status — advance status. */
export async function setPeriodStatus(
  companyID: string,
  periodID: string,
  status: PeriodInfo['status'],
): Promise<{ status: string }> {
  return request(`/c/${companyID}/gl/periods/${periodID}/status`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status }),
  });
}

/** POST /api/c/{companyID}/gl/periods/year-end-close?fiscal_year=YYYY */
export async function yearEndClose(
  companyID: string,
  fiscalYear: number,
): Promise<PostedEntry> {
  return request(`/c/${companyID}/gl/periods/year-end-close?fiscal_year=${fiscalYear}`, {
    method: 'POST',
  });
}

/**
 * POST /api/c/{companyID}/gl/periods/fiscal-years — create the twelve periods
 * of a fiscal year (e.g. a past year for back-dated entries). The current and
 * next year are created automatically by the server. Idempotent.
 */
export async function openFiscalYear(
  companyID: string,
  fiscalYear: number,
): Promise<{ fiscal_year: number; created: number }> {
  return request(`/c/${companyID}/gl/periods/fiscal-years`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ fiscal_year: fiscalYear }),
  });
}

/** POST /api/c/{companyID}/gl/periods/{periodID}/month-end-close */
export async function monthEndClose(
  companyID: string,
  periodID: string,
): Promise<{ period_id: string; entry_id: string; entry_no: string }> {
  return request(`/c/${companyID}/gl/periods/${periodID}/month-end-close`, { method: 'POST' });
}

// ── Payroll ─────────────────────────────────────────────────────────────────

const pr = (companyID: string) => `/c/${companyID}/payroll`;

export async function getPayrollSettings(companyID: string): Promise<PayrollSettings> {
  return request(`${pr(companyID)}/settings`);
}

export async function updatePayrollSettings(companyID: string, s: PayrollSettings): Promise<PayrollSettings> {
  return request(`${pr(companyID)}/settings`, json('PUT', s));
}

export async function listEmployees(companyID: string): Promise<Employee[]> {
  return request(`${pr(companyID)}/employees`);
}

export async function getEmployee(companyID: string, id: string): Promise<Employee> {
  return request(`${pr(companyID)}/employees/${id}`);
}

export async function createEmployee(companyID: string, e: Partial<Employee>): Promise<Employee> {
  return request(`${pr(companyID)}/employees`, json('POST', e));
}

export async function updateEmployee(companyID: string, id: string, e: Partial<Employee>): Promise<Employee> {
  return request(`${pr(companyID)}/employees/${id}`, json('PUT', e));
}

export async function setYTDOpening(companyID: string, id: string, y: YTDOpening): Promise<Employee> {
  return request(`${pr(companyID)}/employees/${id}/ytd/${y.tax_year}`, json('PUT', y));
}

export async function listPayRuns(companyID: string): Promise<PayRun[]> {
  return request(`${pr(companyID)}/runs`);
}

export async function getPayRun(companyID: string, id: string): Promise<PayRun> {
  return request(`${pr(companyID)}/runs/${id}`);
}

export async function createPayRun(
  companyID: string,
  body: { pay_frequency: number; period_start: string; period_end: string; pay_date: string; memo?: string },
): Promise<PayRun> {
  return request(`${pr(companyID)}/runs`, json('POST', body));
}

export async function deletePayRun(companyID: string, id: string): Promise<void> {
  return request(`${pr(companyID)}/runs/${id}`, { method: 'DELETE' });
}

export async function addPayRunEmployee(companyID: string, id: string, employeeID: string): Promise<PayRun> {
  return request(`${pr(companyID)}/runs/${id}/lines`, json('POST', { employee_id: employeeID }));
}

export async function updatePayLine(
  companyID: string,
  id: string,
  lineID: string,
  body: { hours?: string; gross?: string },
): Promise<PayRun> {
  return request(`${pr(companyID)}/runs/${id}/lines/${lineID}`, json('PATCH', body));
}

export async function removePayLine(companyID: string, id: string, lineID: string): Promise<PayRun> {
  return request(`${pr(companyID)}/runs/${id}/lines/${lineID}`, { method: 'DELETE' });
}

export async function payRunAction(
  companyID: string,
  id: string,
  action: 'calculate' | 'finalize' | 'reopen',
): Promise<PayRun> {
  return request(`${pr(companyID)}/runs/${id}/${action}`, { method: 'POST' });
}
