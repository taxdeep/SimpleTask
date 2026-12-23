import { json, request } from './api';

/** "INV-" + 12 + 6 digits = "INV-000012". */
export const formatNumber = (lead: string, n: number, digits: number) => lead + String(n).padStart(digits, '0');

/** The running number of a typed number that starts with lead, else null. */
export function runningNumber(typed: string, lead: string): number | null {
  const rest = typed.startsWith(lead) ? typed.slice(lead.length) : '';
  return /^\d{1,14}$/.test(rest) ? Number(rest) : null;
}

/** One document type on the numbering page. */
export interface NumberingRow {
  module: string;
  type: string;
  prefix: string;
  /** The year is part of the number, which starts again at 1 every year. */
  yearly: boolean;
  digits: number;
  /** The next running number: without years, and this year's with them. */
  next: number;
  next_yearly: number;
  number: string;
}
export interface Numbering { year: number; items: NumberingRow[] }

/** next is left out unless it was changed, so an old page never turns a counter back. */
export type NumberingChange = Pick<NumberingRow, 'module' | 'type' | 'prefix' | 'yearly' | 'digits'> & { next?: number };

export const getNumbering = (companyID: string): Promise<Numbering> => request(`/c/${companyID}/numbering`);
export const putNumbering = (companyID: string, items: NumberingChange[]): Promise<Numbering> =>
  request(`/c/${companyID}/numbering`, json('PUT', { items }));
