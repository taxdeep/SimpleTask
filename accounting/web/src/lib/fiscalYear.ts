import type { Company } from './types';

/**
 * Derive the company's current fiscal year from its fiscal_year_start.
 *
 * PostgreSQL returns fiscal_year_start as "YYYY-MM-DD". The fiscal year is the
 * interval [start, start + 1 year). Given today, the current fiscal year is
 * the fiscal year that contains it.
 *
 * Examples (start = 2025-04-01):
 *   today 2026-12-16 → fiscal year 2026  (started 2026-04-01)
 *   today 2026-02-15 → fiscal year 2025  (started 2025-04-01)
 *   today 2026-04-01 → fiscal year 2026  (boundary day belongs to the new year)
 *
 * A calendar-year start (month 1, day 1) degenerates to the calendar year.
 */
export function currentFiscalYear(
  company?: Pick<Company, 'FiscalYearStart'>,
  now: Date = new Date(),
): number {
  const start = company?.FiscalYearStart;
  if (!start) {
    return now.getFullYear();
  }
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(start);
  if (!m) {
    return now.getFullYear();
  }
  const startMonth = Number(m[2]); // 1-based
  const startDay = Number(m[3]);

  const todayMonth = now.getMonth() + 1; // 1-based
  const todayDay = now.getDate();

  // Compare (month, day) only — the year field of fiscal_year_start is the seed
  // year, not necessarily the year of the current fiscal year.
  const inMonthBefore = (tm: number, td: number): boolean =>
    tm < startMonth || (tm === startMonth && td < startDay);

  if (!inMonthBefore(todayMonth, todayDay)) {
    // Today is at or after the start within its calendar year → the fiscal year
    // began this calendar year.
    return now.getFullYear();
  }
  // Today is before the start within its calendar year → we are in the previous
  // fiscal year, which began the previous calendar year.
  return now.getFullYear() - 1;
}

/** Format a date as YYYY-MM-DD (local time). */
export function formatDate(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Today's date as YYYY-MM-DD, local time. */
export function todayStr(now: Date = new Date()): string {
  return formatDate(now);
}

/**
 * Add N months to a YYYY-MM-DD string, clamping the day to the last day of the
 * target month so a due date never silently rolls over into a later month:
 *
 *   2026-01-31 + 1 month -> 2026-02-28   (NOT 2026-03-03)
 *   2026-01-15 + 1 month -> 2026-02-15
 *   2024-01-31 + 1 month -> 2024-02-29   (leap year)
 *
 * `new Date(y, m, d)` alone is not enough: it normalises an out-of-range day
 * forward (Feb 31 becomes Mar 3), which is the wrong direction for a due date.
 */
export function addMonths(dateStr: string, n: number): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(dateStr);
  if (!m) {
    return todayStr();
  }
  const year = Number(m[1]);
  const month = Number(m[2]) - 1; // 0-based
  const day = Number(m[3]);

  // Last day of the target month (day 0 of the next month).
  const target = new Date(year, month + n, 1);
  const lastDay = new Date(target.getFullYear(), target.getMonth() + 1, 0).getDate();
  target.setDate(Math.min(day, lastDay));
  return formatDate(target);
}

/**
 * The fiscal period range [start, end) for a fiscal year, as YYYY-MM-DD.
 * `start` is the first day of the fiscal year; `end` is the first day of the
 * next fiscal year (exclusive).
 *
 * The end date is built by advancing the calendar year only — never by adding
 * a month or setting the day — so a fiscal year starting on 29 February ends on
 * 1 March the following year instead of silently shifting a month.
 */
export function fiscalYearRange(
  year: number,
  company?: Pick<Company, 'FiscalYearStart'>,
): { start: string; end: string } {
  const start = company?.FiscalYearStart;
  const m = start ? /^(\d{4})-(\d{2})-(\d{2})/.exec(start) : null;
  if (!m) {
    return { start: `${year}-01-01`, end: `${year + 1}-01-01` };
  }
  const sm = Number(m[2]);
  const sd = Number(m[3]);
  // 29 Feb in a non-leap target year: clamp to 28 Feb.
  const nextLastDay = new Date(year + 1, sm, 0).getDate();
  const p = (n: number) => String(n).padStart(2, '0');
  return {
    start: `${year}-${p(sm)}-${p(Math.min(sd, new Date(year, sm, 0).getDate()))}`,
    end: `${year + 1}-${p(sm)}-${p(Math.min(sd, nextLastDay))}`,
  };
}
