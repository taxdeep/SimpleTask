import { evalAmount } from './calc.ts';
import type { Employee, PayRun } from './types';

export const PROVINCES = ['AB', 'BC', 'MB', 'NB', 'NL', 'NS', 'NT', 'NU', 'ON', 'PE', 'SK', 'YT'];
export const FREQUENCIES = [52, 26, 24, 12];

const iso = (d: Date) => d.toISOString().slice(0, 10);
const addDays = (s: string, n: number) => iso(new Date(Date.parse(s) + n * 86_400_000));
const monthEnd = (s: string) => iso(new Date(Date.UTC(Number(s.slice(0, 4)), Number(s.slice(5, 7)), 0)));

/** The period after the latest regular run of this frequency, paid as many days after its end as that one. */
export function nextPeriod(runs: PayRun[], freq: number): { start: string; end: string; pay: string } | null {
  const last = runs
    .filter((r) => r.pay_frequency === freq && r.run_type === 'regular' && r.status !== 'void')
    .reduce<PayRun | null>((a, r) => (!a || r.period_end > a.period_end ? r : a), null);
  if (!last) return null;
  const start = addDays(last.period_end, 1);
  let end: string;
  if (freq === 12) end = start.endsWith('-01') ? monthEnd(start) : addDays(start, 29);
  else if (freq === 24) end = Number(start.slice(8)) <= 15 ? `${start.slice(0, 8)}15` : monthEnd(start);
  else end = addDays(start, freq === 26 ? 13 : 6);
  const lag = Math.round((Date.parse(last.pay_date) - Date.parse(last.period_end)) / 86_400_000);
  return { start, end, pay: addDays(end, lag) };
}

export function datesBetween(start: string, end: string): string[] {
  const out: string[] = [];
  for (let d = start; d <= end && out.length < 62; d = addDays(d, 1)) out.push(d);
  return out;
}

/** Text in a number field that is not a non-negative number or sum. */
export const isBad = (s: string) => s.trim() !== '' && !((evalAmount(s) ?? -1) >= 0);

/** BC: 6% vacation pay is due once five years of employment are complete. */
export function vacationRateLow(e: Pick<Employee, 'province' | 'hire_date' | 'vacation_method' | 'vacation_rate' | 'status'>, today: string): boolean {
  if (e.province !== 'BC' || e.vacation_method === 'none' || e.status === 'terminated' || !e.hire_date) return false;
  const five = `${Number(e.hire_date.slice(0, 4)) + 5}${e.hire_date.slice(4)}`;
  return Number(e.vacation_rate) < (today >= five ? 6 : 4);
}

/** Number `count` cheques from `start`, keeping its leading zeros. */
export function chequeNumbers(start: string, count: number): string[] {
  const s = start.trim();
  if (!/^\d{1,15}$/.test(s)) return [];
  return Array.from({ length: count }, (_, i) => String(BigInt(s) + BigInt(i)).padStart(s.length, '0'));
}

const plain = (s: string) => s.trim().toLowerCase().replace(/[\s,]+/g, ' ');
const noZeros = (s: string) => plain(s).replace(/^0+(?=.)/, '');

/** Does the text name this employee: number (leading zeros ignored) or either name order? */
export function isEmployee(text: string, e: { employee_no: string; employee_name: string }): boolean {
  const want = plain(text);
  if (!want) return false;
  if (noZeros(text) === noZeros(e.employee_no)) return true;
  const words = plain(e.employee_name).split(' ').sort().join(' ');
  return want.split(' ').sort().join(' ') === words;
}

/** What a T4 still needs from the employee's file. */
export function missingForT4(e: Employee): ('sin' | 'address')[] {
  const out: ('sin' | 'address')[] = [];
  if (!e.sin_last3) out.push('sin');
  if (!e.address_line || !e.city || !e.postal_code) out.push('address');
  return out;
}

/**
 * The employee number to offer for a new employee: one more than the largest
 * of the kind most employees have ("E-007" → "E-008"), "001" for the first.
 */
export function nextEmployeeNo(used: string[]): string {
  const kinds = new Map<string, { count: number; max: number; digits: number }>();
  for (const no of used) {
    const m = /^(.*?)(\d{1,12})$/.exec(no.trim());
    if (!m) continue;
    const k = kinds.get(m[1]) ?? { count: 0, max: 0, digits: 0 };
    const n = Number(m[2]);
    kinds.set(m[1], { count: k.count + 1, max: Math.max(k.max, n), digits: n >= k.max ? m[2].length : k.digits });
  }
  let best: [string, { count: number; max: number; digits: number }] = ['', { count: 0, max: 0, digits: 3 }];
  for (const k of kinds) if (k[1].count > best[1].count) best = k;
  return best[0] + String(best[1].max + 1).padStart(best[1].digits, '0');
}
