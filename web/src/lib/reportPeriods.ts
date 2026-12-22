/**
 * Report periods: the presets of the period picker, the columns a range
 * splits into (months, fiscal quarters, fiscal years) and the range a
 * comparison column covers. Dates are YYYY-MM-DD strings, computed in UTC
 * so no time zone shifts a day.
 */

export type Preset =
  | 'today'
  | 'this_month'
  | 'this_month_to_date'
  | 'last_month'
  | 'this_quarter'
  | 'this_quarter_to_date'
  | 'last_quarter'
  | 'this_year'
  | 'this_year_to_date'
  | 'last_year'
  | 'last_year_to_date'
  | 'last_12_months'
  | 'custom';

export const PRESETS: Preset[] = [
  'today', 'this_month', 'this_month_to_date', 'last_month',
  'this_quarter', 'this_quarter_to_date', 'last_quarter',
  'this_year', 'this_year_to_date', 'last_year', 'last_year_to_date',
  'last_12_months', 'custom',
];

export type ColumnsBy = 'total' | 'month' | 'quarter' | 'year';
/** The periods a report can be compared with. */
export type Compare = 'prev_year' | 'prev_period' | 'ytd' | 'prev_ytd' | 'custom';
/** Percentage columns: of the row's, or of the column's, total. */
export type Share = 'pct_row' | 'pct_col' | 'pct_expense' | 'pct_income';

export interface Range {
  from: string;
  to: string;
}

const pad = (n: number) => String(n).padStart(2, '0');

function parse(s: string): Date {
  const [y, m, d] = s.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, d));
}

function fmt(d: Date): string {
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

export function addDays(s: string, n: number): string {
  const d = parse(s);
  d.setUTCDate(d.getUTCDate() + n);
  return fmt(d);
}

/** The last day of s's month. */
export function endOfMonth(s: string): string {
  const d = parse(s);
  return fmt(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)));
}

/** s plus n months, the day clamped to the target month's length. */
export function shiftMonths(s: string, n: number): string {
  const d = parse(s);
  const target = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + n, 1));
  const last = new Date(Date.UTC(target.getUTCFullYear(), target.getUTCMonth() + 1, 0)).getUTCDate();
  target.setUTCDate(Math.min(d.getUTCDate(), last));
  return fmt(target);
}

const isMonthStart = (s: string) => s.endsWith('-01');
const isMonthEnd = (s: string) => endOfMonth(s) === s;

/** Whole months from a month's first day to a month's last day, else 0. */
function wholeMonths(r: Range): number {
  if (!isMonthStart(r.from) || !isMonthEnd(r.to)) return 0;
  const a = parse(r.from);
  const b = parse(r.to);
  return (b.getUTCFullYear() - a.getUTCFullYear()) * 12 + b.getUTCMonth() - a.getUTCMonth() + 1;
}

/**
 * The start of the fiscal year containing s. fyStart is the company's
 * fiscal_year_start ("YYYY-MM-DD"; only month and day matter).
 */
export function fiscalYearStart(s: string, fyStart = '2000-01-01'): string {
  const [, fm, fd] = fyStart.split('-').map(Number);
  const y = Number(s.slice(0, 4));
  let start = `${y}-${pad(fm)}-${pad(fd)}`;
  if (start > s) start = `${y - 1}-${pad(fm)}-${pad(fd)}`;
  return start;
}

/** The fiscal quarter (3 months from the fiscal year start) containing s. */
function fiscalQuarter(s: string, fyStart: string): Range {
  const ys = fiscalYearStart(s, fyStart);
  for (let q = 0; q < 4; q++) {
    const from = shiftMonths(ys, q * 3);
    const to = addDays(shiftMonths(ys, q * 3 + 3), -1);
    if (s >= from && s <= to) return { from, to };
  }
  return { from: ys, to: addDays(shiftMonths(ys, 12), -1) };
}

/** The range a preset covers on `today`. */
export function presetRange(p: Preset, today: string, fyStart?: string): Range {
  const monthStart = `${today.slice(0, 7)}-01`;
  const ys = fiscalYearStart(today, fyStart);
  const ye = addDays(shiftMonths(ys, 12), -1);
  const q = fiscalQuarter(today, fyStart ?? '2000-01-01');
  switch (p) {
    case 'today':
      return { from: today, to: today };
    case 'this_month':
      return { from: monthStart, to: endOfMonth(today) };
    case 'this_month_to_date':
      return { from: monthStart, to: today };
    case 'last_month': {
      const from = shiftMonths(monthStart, -1);
      return { from, to: endOfMonth(from) };
    }
    case 'this_quarter':
      return q;
    case 'this_quarter_to_date':
      return { from: q.from, to: today };
    case 'last_quarter': {
      const from = shiftMonths(q.from, -3);
      return { from, to: addDays(q.from, -1) };
    }
    case 'this_year':
      return { from: ys, to: ye };
    case 'this_year_to_date':
      return { from: ys, to: today };
    case 'last_year':
      return { from: shiftMonths(ys, -12), to: addDays(ys, -1) };
    case 'last_year_to_date':
      return { from: shiftMonths(ys, -12), to: shiftMonths(today, -12) };
    case 'last_12_months':
      return { from: addDays(shiftMonths(today, -12), 1), to: today };
    default:
      return { from: ys, to: today };
  }
}

/** The ranges `by` splits r into, clipped to r. At most `max` columns. */
export function splitRange(r: Range, by: ColumnsBy, fyStart?: string, max = 60): Range[] {
  if (by === 'total' || !r.from || r.from > r.to) return [r];
  const out: Range[] = [];
  let from = r.from;
  while (from <= r.to && out.length < max) {
    let end: string;
    if (by === 'month') end = endOfMonth(from);
    else if (by === 'quarter') end = fiscalQuarter(from, fyStart ?? '2000-01-01').to;
    else end = addDays(shiftMonths(fiscalYearStart(from, fyStart), 12), -1);
    const to = end < r.to ? end : r.to;
    out.push({ from, to });
    from = addDays(to, 1);
  }
  return out;
}

/** The length, in months, of the period a "to date" preset is part of. */
const TO_DATE: Partial<Record<Preset, number>> = {
  this_month_to_date: 1, this_quarter_to_date: 3, this_year_to_date: 12, last_year_to_date: 12,
};

/** r, n months earlier; a month's last day stays a month's last day. */
function shiftBack(r: Range, n: number): Range {
  const to = shiftMonths(r.to, -n);
  return { from: r.from ? shiftMonths(r.from, -n) : '', to: isMonthEnd(r.to) ? endOfMonth(to) : to };
}

/** The range a comparison column covers; a custom one is the user's own dates. */
export function compareRange(r: Range, cmp: Exclude<Compare, 'custom'>, fyStart?: string, preset?: Preset): Range {
  if (cmp === 'ytd') return { from: fiscalYearStart(r.to, fyStart), to: r.to };
  if (cmp === 'prev_ytd') return compareRange(compareRange(r, 'ytd', fyStart), 'prev_year');
  if (cmp === 'prev_year') {
    return shiftBack(r, 12);
  }
  // Previous period. Of a period "to date": the period before, up to the same day.
  if (preset && TO_DATE[preset]) return shiftBack(r, TO_DATE[preset]!);
  // Else the same number of whole months, or of days, just before.
  const months = wholeMonths(r);
  if (months > 0) {
    const from = shiftMonths(r.from, -months);
    return { from, to: addDays(r.from, -1) };
  }
  const days = Math.round((parse(r.to).getTime() - parse(r.from).getTime()) / 86400000) + 1;
  return { from: addDays(r.from, -days), to: addDays(r.from, -1) };
}
