import type { TKey } from './i18n';
import { toUnits } from './money.ts';

/** How far a document is settled: its wording, and the badge's colour. No key: a status not known here. */
export interface DocState {
  tone: 'success' | 'warning' | 'info' | 'neutral';
  key?: TKey;
}

const VOID: DocState = { tone: 'neutral', key: 'status.void' };

/** Invoice / bill: open, partly settled, settled, void. */
export function docState(status: string): DocState {
  switch (status) {
    case 'paid':
      return { tone: 'success', key: 'status.doc.paid' };
    case 'partial':
      return { tone: 'warning', key: 'status.doc.partial' };
    case 'posted':
      return { tone: 'info', key: 'status.doc.posted' };
    case 'void':
      return VOID;
    default:
      return { tone: 'neutral' };
  }
}

/** Receipt / payment / credit: how much of it is allocated to documents. */
export function allocState(status: string, amount: string, unallocated: string): DocState {
  if (status === 'void') return VOID;
  const left = toUnits(unallocated);
  if (left <= 0n) return { tone: 'success', key: 'status.alloc.full' };
  if (left < toUnits(amount)) return { tone: 'warning', key: 'status.alloc.partial' };
  return { tone: 'info', key: 'status.alloc.none' };
}
