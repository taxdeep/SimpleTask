import type { DocKind, DocRow } from './docs';
import { toUnits } from './money.ts';

export type PartyDoc = DocRow & { kind: DocKind };

/** On one day: what was owed first, then what settled it. */
const ORDER: Record<DocKind, number> = { docs: 0, credits: 1, payments: 2 };

/** The latest first. */
export function sortActivity(rows: PartyDoc[]): PartyDoc[] {
  return [...rows].sort((a, b) => b.date.localeCompare(a.date) || ORDER[b.kind] - ORDER[a.kind] || b.no.localeCompare(a.no, undefined, { numeric: true }));
}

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
