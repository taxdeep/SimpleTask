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
