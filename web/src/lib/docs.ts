import { json, request, type AllocationInput, type SettleModule } from './api';
import { hasKey, useLang, type TKey } from './i18n';
import type { Allocation, ARLine } from './types';

/**
 * Receivable and payable documents as one shape. The two modules mirror each
 * other — invoices / receipts / credit notes and bills / payments / vendor
 * credits — and differ on the wire only in names, which stop here, so the
 * list, form and detail pages are written once.
 */
export type Mod = SettleModule;
export type DocKind = 'docs' | 'payments' | 'credits';
export const KINDS: DocKind[] = ['docs', 'payments', 'credits'];

/** The collection of a kind: its API path and its page's path. */
export const COLL: Record<Mod, Record<DocKind, string>> = {
  ar: { docs: 'invoices', payments: 'receipts', credits: 'credits' },
  ap: { docs: 'bills', payments: 'payments', credits: 'credits' },
};
/** What the "＋ New" menu calls a kind (?new=, data-create). */
export const CREATE: Record<Mod, Record<DocKind, string>> = {
  ar: { docs: 'invoice', payments: 'receipt', credits: 'credit' },
  ap: { docs: 'bill', payments: 'payment', credits: 'credit' },
};
const SEQUENCE: Record<Mod, Record<DocKind, string>> = {
  ar: CREATE.ar,
  ap: { ...CREATE.ap, credits: 'vcredit' },
};

export const newPath = (companyID: string, mod: Mod, kind: DocKind) =>
  `/c/${companyID}/${mod}/${COLL[mod][kind]}/new?new=${CREATE[mod][kind]}`;

/** Wording: ar.* is the default, ap.* replaces it where a bill reads differently. */
type DocText = TKey extends infer K ? (K extends `ar.${infer R}` ? R : never) : never;
export function useDocText(mod: Mod): (key: DocText) => string {
  const { t } = useLang();
  return (key) => {
    const own = `${mod}.${key}`;
    return t(hasKey(own) ? own : (`ar.${key}` as TKey));
  };
}

/** One document in a list. */
export interface DocRow {
  id: string;
  no: string;
  party_id: string;
  party_name: string;
  currency: string;
  date: string;
  /** "" on payments and credits, and when not set. */
  due_date: string;
  /** posted | partial | paid | void */
  status: string;
  /** A bill's is the vendor's own invoice number. */
  reference: string;
  memo: string;
  total: string;
  /** Settled (invoice, bill) or applied (payment, credit) so far. */
  used: string;
  /** Still owing, or not yet applied. */
  left: string;
}

export interface DocLine {
  id: string;
  account_code: string;
  account_name: string;
  description: string;
  qty: string;
  unit_price: string;
  amount: string;
  tax_code_id: string;
  tax_amount: string;
}

/** A document in full; fields a kind does not have are undefined. */
export interface Doc extends DocRow {
  lines?: DocLine[];
  subtotal?: string;
  tax_breakdown?: { code: string; name: string; amount: string; recoverable?: string }[];
  account_code?: string;
  account_name?: string;
  method?: string;
  /** The invoice or bill a credit was issued against. */
  source_id?: string;
  source_number?: string;
  allocations: (Allocation & { kind: string })[];
  created_at: string;
  created_by_name: string;
  void_reason: string;
  /** Base currency per unit, as posted. */
  exchange_rate?: string;
}

/** One page of a list; totals leave out void documents. */
export interface DocPage {
  items: DocRow[];
  next_cursor: string | null;
  total_count: number;
  totals: { currency: string; total: string; balance: string }[];
  /** Per status, ignoring the status filter; "all" is the sum. */
  status_counts: Record<string, number>;
}

type Wire = Record<string, string | undefined>;
function fromWire<T>(raw: T): T & DocRow {
  const x = raw as Wire;
  return {
    ...raw,
    id: x.id ?? '',
    no: x.invoice_no ?? x.bill_no ?? x.credit_no ?? x.payment_no ?? '',
    party_id: x.contact_id ?? x.vendor_id ?? '',
    party_name: x.contact_name ?? x.vendor_name ?? '',
    currency: x.currency ?? '',
    date: x.issue_date ?? x.bill_date ?? x.payment_date ?? '',
    due_date: x.due_date ?? '',
    status: x.status ?? '',
    reference: x.reference ?? x.vendor_ref ?? '',
    memo: x.memo ?? '',
    total: x.total ?? x.amount ?? '0',
    used: x.amount_paid ?? x.allocated ?? '0',
    left: x.balance ?? x.unallocated ?? '0',
  };
}

const at = (companyID: string, mod: Mod, kind: DocKind) => `/c/${companyID}/${mod}/${COLL[mod][kind]}`;

/** A page of a list with its filters (empty ones are dropped). */
export async function pageDocs(companyID: string, mod: Mod, kind: DocKind, q: Record<string, string | number>): Promise<DocPage> {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== '') p.set(k, String(v));
  const page = await request<DocPage>(`${at(companyID, mod, kind)}?${p}`);
  return { ...page, items: page.items.map(fromWire) };
}

/** Every invoice or bill with an open balance, optionally of one party. */
export async function openDocs(companyID: string, mod: Mod, party = ''): Promise<DocRow[]> {
  const rows = await request<unknown[]>(`${at(companyID, mod, 'docs')}?status=posted,partial${party ? `&party=${party}` : ''}`);
  return (rows ?? []).map((x) => fromWire(x) as DocRow);
}

export async function getDoc(companyID: string, mod: Mod, kind: DocKind, id: string): Promise<Doc> {
  return fromWire(await request<Doc>(`${at(companyID, mod, kind)}/${id}`));
}

/** The number the next document will get, and its parts; nothing is reserved. */
export interface NextNumber {
  number: string;
  /** Everything before the running number, the year included. */
  lead: string;
  next: number;
  digits: number;
}
/** date: the document's; it matters where a type is numbered by year. */
export const nextNumber = (companyID: string, mod: Mod, kind: DocKind, date: string): Promise<NextNumber> =>
  request(`/c/${companyID}/${mod}/next-number?type=${SEQUENCE[mod][kind]}&date=${date}`);

/** A document's journal entry, and its reversal once voided. */
export interface DocEntry {
  kind: 'original' | 'reversal';
  entry_id: string;
  entry_no: number;
  fiscal_year: number;
  date: string;
  lines: { account_code: string; account_name: string; base_debit: string; base_credit: string }[];
}

export async function getDocEntries(companyID: string, mod: Mod, kind: DocKind, id: string): Promise<DocEntry[]> {
  return (await request<{ entries: DocEntry[] }>(`${at(companyID, mod, kind)}/${id}/gl`)).entries;
}

export async function voidDoc(companyID: string, mod: Mod, kind: DocKind, id: string, reason: string): Promise<void> {
  await request(`${at(companyID, mod, kind)}/${id}/void`, json('POST', { reason }));
}

export interface Posted { id: string; no: string; total: string }
/** Invoices, bills and payments answer with capitalised keys, credits do not. */
function posted(r: Wire): Posted {
  return {
    id: r.ID ?? r.id ?? '',
    no: r.InvoiceNo ?? r.BillNo ?? r.PaymentNo ?? r.credit_no ?? '',
    total: r.Total ?? r.Amount ?? r.total ?? '0',
  };
}

/** What every document has when it is posted. */
interface NewBase {
  /** Empty: the next number of the sequence. */
  no: string;
  /** With a typed number: the sequence goes on from there. */
  goOn: boolean;
  party_id: string;
  currency: string;
  /** Empty: the published rate of the date. */
  exchange_rate: string;
  date: string;
  reference: string;
  memo: string;
  /** One per form: a retry posts nothing twice. */
  idempotency_key: string;
}
/** An invoice, bill or credit as its form gives it. */
export interface DocRequest extends Omit<NewBase, 'idempotency_key'> {
  due_date?: string;
  lines: ARLine[];
  /** Bills: the vendor's tax amount per code, where it differs from the computed. */
  tax_overrides?: { code: string; amount: string }[];
}
const base = (mod: Mod, b: NewBase) => ({
  [mod === 'ar' ? 'contact_id' : 'vendor_id']: b.party_id || undefined,
  currency: b.currency,
  exchange_rate: b.exchange_rate || undefined,
  continue_numbering: (b.no !== '' && b.goOn) || undefined,
  memo: b.memo || undefined,
  idempotency_key: b.idempotency_key,
});

/** Post an invoice, bill or credit; a credit with source_id is applied to that document, up to its balance. */
export async function postDoc(companyID: string, mod: Mod, kind: 'docs' | 'credits', b: NewBase & DocRequest & { source_id?: string }): Promise<Posted> {
  const names = kind === 'credits' ? ['credit_no', 'issue_date'] : mod === 'ar' ? ['invoice_no', 'issue_date'] : ['bill_no', 'bill_date'];
  return posted(await request<Wire>(at(companyID, mod, kind), json('POST', {
    ...base(mod, b),
    [names[0]]: b.no,
    [names[1]]: b.date,
    [mod === 'ar' ? 'reference' : 'vendor_ref']: b.reference || undefined,
    due_date: kind === 'docs' ? b.due_date : undefined,
    source_id: b.source_id,
    lines: b.lines,
    tax_overrides: mod === 'ap' ? b.tax_overrides : undefined,
  })));
}

/** Post a receipt (AR) or payment (AP), applied to the given documents; the rest stays with the party. */
export async function postPayment(companyID: string, mod: Mod, b: NewBase & {
  amount: string;
  allocations: AllocationInput[];
  /** The account the money goes to or comes from. */
  account_code?: string;
  /** cash | cheque | transfer | card | other */
  method?: string;
}): Promise<Posted> {
  return posted(await request<Wire>(at(companyID, mod, 'payments'), json('POST', {
    ...base(mod, b),
    payment_no: b.no,
    payment_date: b.date,
    reference: b.reference || undefined,
    amount: b.amount,
    allocations: b.allocations.length ? b.allocations : undefined,
    account_code: b.account_code || undefined,
    method: b.method || undefined,
  })));
}
