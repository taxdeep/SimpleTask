// search.ts — the one matching rule shared by the global search, the typeahead
// pickers (Combobox) and the list filters, so "what matches" is the same
// everywhere in the app.
//
// Rules: case-insensitive; the query is split on whitespace and EVERY token
// must appear somewhere in the fields (so "acme inv" finds an Acme invoice).
// The first field is the primary one (code / number / name): hits there rank
// higher, and an exact or prefix hit ranks highest.

import { fmtUnits, plainUnits, toUnits } from './money';

/** Lower-case and trim; tolerant of null/undefined fields. */
export function norm(s: string | null | undefined): string {
  return (s ?? '').toLowerCase().trim();
}

/** Split a query into lower-case tokens. Empty query → []. */
export function tokens(query: string): string[] {
  return norm(query).split(/\s+/).filter(Boolean);
}

/** A token as a plain amount ("$1,234.5" → "1234.5"); "" when it is not one. */
function amountToken(tok: string): string {
  return /^[$€£¥]?\d[\d,]*(\.\d*)?$/.test(tok) ? tok.replace(/[$€£¥,]/g, '') : '';
}

/** The query as one amount for the server to look up; "" when it is not one. */
export function queryAmount(query: string): string {
  const toks = tokens(query);
  return toks.length === 1 ? amountToken(toks[0]).replace(/\.$/, '') : '';
}

/** The query with its amounts as they are shown ("1234.5" → "1,234.5"), for highlighting. */
export function amountQuery(query: string): string {
  return tokens(query).map((tok) => {
    const a = amountToken(tok);
    if (!a) return tok;
    const [int, frac] = a.split('.');
    return fmtUnits(toUnits(int), 0) + (frac === undefined ? '' : `.${frac}`);
  }).join(' ');
}

/** Exactly this amount, or one that starts with it while it is being typed. */
function amountScore(tok: string, amount: string): number {
  const a = amountToken(tok);
  if (!a) return 0;
  const units = toUnits(amount);
  if (toUnits(a) === units) return 80;
  return plainUnits(units).startsWith(a) ? 5 : 0;
}

/**
 * Score how well `fields` match `query`. Returns 0 for no match (some token
 * missing), otherwise a positive score — higher is better. An empty query
 * matches everything with score 1.
 *
 * `amount` is matched as a number, not as text: "100.52" finds 100.52 but not
 * 1,100.52, however either is written.
 */
export function matchScore(query: string, fields: (string | null | undefined)[], amount?: string): number {
  const toks = tokens(query);
  if (toks.length === 0) return 1;
  const normed = fields.map(norm);
  const primary = normed[0] ?? '';
  const all = normed.join(' ');
  let score = 0;
  for (const tok of toks) {
    const text = !all.includes(tok) ? 0
      : primary === tok ? 100
        : primary.startsWith(tok) ? 50
          : primary.includes(tok) ? 20
            : 5;
    const best = Math.max(text, amount ? amountScore(tok, amount) : 0);
    if (best === 0) return 0;
    score += best;
  }
  // Prefer shorter primaries on ties ("4000" before "40001").
  return score + 1 / (1 + primary.length);
}

/** Filter + rank `items` by `query`. Keeps input order for an empty query. */
export function rank<T>(items: T[], query: string, fields: (item: T) => (string | null | undefined)[]): T[] {
  if (tokens(query).length === 0) return items;
  return items
    .map((item, i) => ({ item, i, s: matchScore(query, fields(item)) }))
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s || a.i - b.i)
    .map((x) => x.item);
}

/**
 * Split `text` into segments marking where query tokens occur, for rendering
 * the matched parts in bold. Overlapping hits are merged.
 */
export function highlightSegments(text: string, query: string): { text: string; hit: boolean }[] {
  const toks = tokens(query);
  if (!text || toks.length === 0) return [{ text, hit: false }];
  const lower = text.toLowerCase();
  const marks = new Array<boolean>(text.length).fill(false);
  for (const tok of toks) {
    let from = 0;
    for (;;) {
      const at = lower.indexOf(tok, from);
      if (at < 0) break;
      for (let k = at; k < at + tok.length; k++) marks[k] = true;
      from = at + tok.length;
    }
  }
  const out: { text: string; hit: boolean }[] = [];
  for (let i = 0; i < text.length; i++) {
    const last = out[out.length - 1];
    if (last && last.hit === marks[i]) last.text += text[i];
    else out.push({ text: text[i], hit: marks[i] });
  }
  return out;
}
