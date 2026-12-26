import { toUnits } from './money';
import type { StatementNode } from './types';

/** The node with this key, at any depth. */
export function nodeOf(rows: StatementNode[] | undefined, key: string): StatementNode | undefined {
  for (const n of rows ?? []) {
    const hit = n.key === key ? n : nodeOf(n.children, key);
    if (hit) return hit;
  }
  return undefined;
}

/** First amount of the node with this key (a section's total, a line's amount); 0 when absent. */
export function amountOf(rows: StatementNode[] | undefined, key: string): bigint {
  const n = nodeOf(rows, key);
  return n ? toUnits((n.total ?? n.amounts ?? [])[0]) : 0n;
}
