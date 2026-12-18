// money.ts — exact decimal arithmetic for amounts shown in the UI.
//
// The API sends amounts as decimal strings (ADR D2: never floats). Adding them
// as JS numbers drifts (0.1 + 0.2), which is visible in report totals that
// must tie out exactly. Here amounts are BigInt counts of 1/10000 (the
// NUMERIC(20,4) scale used by the backend), so sums are exact.

const SCALE = 4;
const ONE = 10n ** BigInt(SCALE);

/** Parse "1234.5", "-0.25", "1,200.00" into 1/10000 units. Bad input → 0. */
export function toUnits(s: string | null | undefined): bigint {
  const m = /^\s*(-)?(\d*)(?:\.(\d*))?\s*$/.exec((s ?? '').replace(/,/g, ''));
  if (!m || (m[2] === '' && (m[3] ?? '') === '')) return 0n;
  const int = BigInt(m[2] || '0');
  // Truncate beyond the 4th decimal (the backend never sends more).
  const frac = BigInt(((m[3] ?? '') + '0000').slice(0, SCALE));
  const u = int * ONE + frac;
  return m[1] ? -u : u;
}

/** Sum amounts exactly. */
export function sumUnits(values: bigint[]): bigint {
  return values.reduce((a, b) => a + b, 0n);
}

/**
 * Format units with `digits` decimals (half away from zero) and thousands
 * separators: 12345678n → "1,234.57".
 */
export function fmtUnits(u: bigint, digits = 2): string {
  const neg = u < 0n;
  let abs = neg ? -u : u;
  const drop = 10n ** BigInt(SCALE - digits);
  abs = (abs + drop / 2n) / drop; // round half away from zero
  const unit = 10n ** BigInt(digits);
  const int = (abs / unit).toLocaleString('en-US');
  const frac = digits > 0 ? '.' + (abs % unit).toString().padStart(digits, '0') : '';
  return (neg && abs !== 0n ? '-' : '') + int + frac;
}

/** debit - credit of a row, in units. */
export function netUnits(r: { Debit: string; Credit: string }): bigint {
  return toUnits(r.Debit) - toUnits(r.Credit);
}

/** Units as a plain decimal for inputs and the API: 12345000n → "1234.50". */
export function plainUnits(u: bigint, digits = 2): string {
  return fmtUnits(u, digits).replace(/,/g, '');
}
