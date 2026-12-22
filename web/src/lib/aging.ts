import { listAPBills, listAPCredits, listAPPayments, listARCredits, listARInvoices, listARReceipts } from './api';
import { toUnits } from './money';

/**
 * Aging of open invoices or bills as of a date: each document's balance in
 * a bucket by days past its due date (no due date: not due, as the server's
 * "overdue" filter has it). Receipts, payments and credit notes not applied
 * yet reduce what is owed; they have a column of their own, so they never
 * hide an overdue document, and the total agrees with the control account.
 * Computed from the AR / AP lists, whose balances are today's (so the report
 * is "as of today").
 */

export const BUCKETS = ['current', 'd1_30', 'd31_60', 'd61_90', 'd90_plus', 'unapplied'] as const;
export type Bucket = (typeof BUCKETS)[number];

export interface OpenDoc {
  id: string;
  no: string;
  /** invoice / bill, or an unapplied receipt, payment or credit note. */
  kind: 'doc' | 'payment' | 'credit';
  partyID: string;
  party: string;
  currency: string;
  date: string;
  due: string;
  /** What is still open, positive also for unapplied credits. */
  balance: string;
}

export interface AgingDoc extends OpenDoc {
  daysPastDue: number;
  bucket: Bucket;
  units: bigint;
}

export interface AgingRow {
  id: string;
  party: string;
  currency: string;
  buckets: Record<Bucket, bigint>;
  total: bigint;
  docs: AgingDoc[];
}

export interface AgingGroup {
  currency: string;
  rows: AgingRow[];
  totals: Record<Bucket, bigint>;
  total: bigint;
}

const zeroBuckets = (): Record<Bucket, bigint> => ({ current: 0n, d1_30: 0n, d31_60: 0n, d61_90: 0n, d90_plus: 0n, unapplied: 0n });

const dayMs = 86400000;
const days = (from: string, to: string) =>
  Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / dayMs);

export function bucketOf(daysPastDue: number): Bucket {
  if (daysPastDue <= 0) return 'current';
  if (daysPastDue <= 30) return 'd1_30';
  if (daysPastDue <= 60) return 'd31_60';
  if (daysPastDue <= 90) return 'd61_90';
  return 'd90_plus';
}

/** Open documents grouped by currency, then by party (largest balance first). */
export function aging(docs: OpenDoc[], asOf: string, noName: string): AgingGroup[] {
  const groups = new Map<string, Map<string, AgingRow>>();
  for (const d of docs) {
    const open = toUnits(d.balance);
    if (open === 0n) continue;
    const party = d.party || noName;
    const owed = d.kind === 'doc';
    const units = owed ? open : -open;
    const daysPastDue = owed && d.due ? days(d.due, asOf) : 0;
    const doc: AgingDoc = { ...d, party, daysPastDue, bucket: owed ? bucketOf(daysPastDue) : 'unapplied', units };
    const byParty = groups.get(d.currency) ?? new Map<string, AgingRow>();
    groups.set(d.currency, byParty);
    const row = byParty.get(d.partyID) ?? { id: d.partyID, party, currency: d.currency, buckets: zeroBuckets(), total: 0n, docs: [] };
    byParty.set(d.partyID, row);
    row.buckets[doc.bucket] += units;
    row.total += units;
    row.docs.push(doc);
  }
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([currency, byParty]) => {
      const rows = [...byParty.values()].sort((a, b) => (b.total > a.total ? 1 : b.total < a.total ? -1 : a.party.localeCompare(b.party)));
      for (const r of rows) r.docs.sort((a, b) => (a.due || a.date).localeCompare(b.due || b.date));
      const totals = zeroBuckets();
      let total = 0n;
      for (const r of rows) {
        for (const b of BUCKETS) totals[b] += r.buckets[b];
        total += r.total;
      }
      return { currency, rows, totals, total };
    });
}

/** Everything open in A/R or A/P: documents and unapplied credits. */
export async function openDocs(companyID: string, kind: 'ar' | 'ap'): Promise<OpenDoc[]> {
  let docs: (OpenDoc & { status: string })[];
  if (kind === 'ar') {
    const [inv, rec, cr] = await Promise.all([listARInvoices(companyID), listARReceipts(companyID), listARCredits(companyID)]);
    docs = [
      ...(inv ?? []).map((d) => ({ id: d.id, no: d.invoice_no, kind: 'doc' as const, partyID: d.contact_id, party: d.contact_name,
        currency: d.currency, date: d.issue_date, due: d.due_date, balance: d.balance, status: d.status })),
      ...(rec ?? []).map((d) => ({ id: d.id, no: d.payment_no, kind: 'payment' as const, partyID: d.contact_id, party: d.contact_name,
        currency: d.currency, date: d.payment_date, due: '', balance: d.unallocated, status: d.status })),
      ...(cr ?? []).map((d) => ({ id: d.id, no: d.credit_no, kind: 'credit' as const, partyID: d.contact_id, party: d.contact_name,
        currency: d.currency, date: d.issue_date, due: '', balance: d.unallocated, status: d.status })),
    ];
  } else {
    const [bills, pay, cr] = await Promise.all([listAPBills(companyID), listAPPayments(companyID), listAPCredits(companyID)]);
    docs = [
      ...(bills ?? []).map((d) => ({ id: d.id, no: d.bill_no, kind: 'doc' as const, partyID: d.vendor_id, party: d.vendor_name,
        currency: d.currency, date: d.bill_date, due: d.due_date, balance: d.balance, status: d.status })),
      ...(pay ?? []).map((d) => ({ id: d.id, no: d.payment_no, kind: 'payment' as const, partyID: d.vendor_id, party: d.vendor_name,
        currency: d.currency, date: d.payment_date, due: '', balance: d.unallocated, status: d.status })),
      ...(cr ?? []).map((d) => ({ id: d.id, no: d.credit_no, kind: 'credit' as const, partyID: d.vendor_id, party: d.vendor_name,
        currency: d.currency, date: d.issue_date, due: '', balance: d.unallocated, status: d.status })),
    ];
  }
  return docs.filter((d) => d.status !== 'void');
}
