import { toUnits } from './money.ts';

/**
 * Amounts typed as arithmetic: "1200/12" → 100, "=(50+25)*2" → 150. Digits,
 * + − * / and brackets only; null when the text is not such an expression.
 */
export function evalAmount(text: string): number | null {
  const s = text.replace(/[,\s]/g, '').replace(/^=/, '');
  if (!s) return null;
  let i = 0;
  const factor = (): number => {
    if (s[i] === '-') { i++; return -factor(); }
    if (s[i] === '+') { i++; return factor(); }
    if (s[i] === '(') {
      i++;
      const v = sum();
      if (s[i++] !== ')') throw new Error('bracket');
      return v;
    }
    const m = /^(\d+\.?\d*|\.\d+)/.exec(s.slice(i));
    if (!m) throw new Error('number');
    i += m[0].length;
    return Number(m[0]);
  };
  const product = (): number => {
    let v = factor();
    while (s[i] === '*' || s[i] === '/') v = s[i++] === '*' ? v * factor() : v / factor();
    return v;
  };
  const sum = (): number => {
    let v = product();
    while (s[i] === '+' || s[i] === '-') v = s[i++] === '+' ? v + product() : v - product();
    return v;
  };
  try {
    const v = sum();
    return i === s.length && Number.isFinite(v) ? v : null;
  } catch {
    return null;
  }
}

/** The amount in whole cents (rounded half away from zero); 0 when empty or not an amount. */
export function toCents(text: string): number {
  return roundCents((evalAmount(text) ?? 0) * 100);
}

/** Round to an integer half away from zero, free of binary noise (1.005 × 100). */
export function roundCents(x: number): number {
  return Math.sign(x) * Math.round(Number(Math.abs(x).toPrecision(15)));
}

/** Cents as a plain amount: 12000 → "120.00". */
export const centsText = (c: number): string => (c / 100).toFixed(2);

/** Digits, grouped by threes or not: "1234.5", "1,234.50", "1 234.50"; not "1,5". */
const GROUPED = /^(\d+|\d{1,3}([, ]\d{3})+)?(\.\d*)?$/;
const isDigits = (s: string) => /\d/.test(s) && GROUPED.test(s);

/** Whether a quantity or a price is a number as it stands (no arithmetic). */
export const isNumber = (s: string): boolean => isDigits(s.trim().replace(/^-/, '')) && !s.trim().includes(' ');

/** Decimals that matter: "1.2300" has 2. */
export const decimals = (s: string): number => (s.trim().split('.')[1] ?? '').replace(/0+$/, '').length;

/**
 * An amount as typed or pasted, in money.ts units: thousands separators, a
 * currency mark, "(100)" for −100 and arithmetic ("1200/12", rounded to
 * cents). null when it is empty or is not certainly an amount ("12abc",
 * "1,5", more than two decimals): never a guess.
 */
export function parseMoney(text: string): bigint | null {
  let s = text.replace(/\s+/g, ' ').replace(/[−–]/g, '-').replace(/[$€£¥]/g, '').replace(/^ ?=/, '').trim();
  const negative = /^\(([^()]*)\)$/.exec(s);
  if (negative && isDigits(negative[1].trim())) s = `-${negative[1].trim()}`;
  const numbers = s.split(/[-+*/()]/).map((x) => x.trim()).filter(Boolean);
  if (numbers.length === 0 || !numbers.every(isDigits)) return null;
  let units: bigint;
  if (/^-? ?[^-+*/()]+$/.test(s)) {
    if (decimals(s) > 2) return null;
    units = toUnits(s.replace(/[, ]/g, ''));
  } else {
    const v = evalAmount(s);
    if (v === null || Math.abs(v) >= 1e13) return null;
    units = BigInt(roundCents(v * 100)) * 100n;
  }
  return units < 10n ** 17n && units > -(10n ** 17n) ? units : null;
}
