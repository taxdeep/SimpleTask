import type { DocKind, DocRow } from './docs';
import { fmtUnits, toUnits } from './money.ts';

export type PartyDoc = DocRow & { kind: DocKind };

/** On one day: what was owed first, then what settled it. */
const ORDER: Record<DocKind, number> = { docs: 0, credits: 1, payments: 2 };

/** The latest first. */
export function sortActivity(rows: PartyDoc[]): PartyDoc[] {
  return [...rows].sort((a, b) => b.date.localeCompare(a.date) || ORDER[b.kind] - ORDER[a.kind] || b.no.localeCompare(a.no, undefined, { numeric: true }));
}

/** The text typed above the transactions: in a number, reference, memo, date or amount. */
export function matches(r: DocRow, text: string): boolean {
  const q = text.trim().toLowerCase();
  if (!q) return true;
  const amount = q.replace(/,/g, '');
  return [r.no, r.reference, r.memo, r.date].some((x) => x.toLowerCase().includes(q))
    || (!!amount && fmtUnits(toUnits(r.total)).replace(/,/g, '').includes(amount));
}

/** Days past the due date; 0 when not late, and for payments and credits. */
export const daysLate = (r: PartyDoc, today: string): number =>
  (r.kind === 'docs' && r.due_date && r.due_date < today ? Math.round((Date.parse(today) - Date.parse(r.due_date)) / 86400000) : 0);

/**
 * What was open after each document, by ID, each currency on its own: invoices
 * or bills add, payments and credits take off, void ones do neither. `rows` as
 * sortActivity gives them, none missing.
 */
export function runningBalance(rows: PartyDoc[]): Map<string, bigint> {
  const at: Record<string, bigint> = {};
  const after = new Map<string, bigint>();
  for (let i = rows.length - 1; i >= 0; i--) {
    const r = rows[i];
    if (r.status === 'void') continue;
    const amount = toUnits(r.total);
    at[r.currency] = (at[r.currency] ?? 0n) + (r.kind === 'docs' ? amount : -amount);
    after.set(r.id, at[r.currency]);
  }
  return after;
}
