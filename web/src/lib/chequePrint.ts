import { getJSON, setJSON } from './storage';
/**
 * Where a cheque's fields go on the paper, and what the user changed about
 * it. Kept in this browser, per account: it depends on the cheques and on
 * the printer.
 */
export const FIELDS = ['date', 'payee', 'amount', 'words', 'address', 'memo'] as const;
export type Field = (typeof FIELDS)[number];
/** 'all' moves the whole page, the stubs included. */
export type Move = Field | 'all';
/** Canada's three (Payments Canada Standard 006). */
export const DATE_FORMATS = ['YYYYMMDD', 'MMDDYYYY', 'DDMMYYYY'] as const;
export type DateFormat = (typeof DATE_FORMATS)[number];

export interface PrintSetup {
  dateFormat: DateFormat;
  /** What the cheque paper does not have printed on it already. */
  company: boolean;
  number: boolean;
  dateMarks: boolean;
  /** Millimetres right and down. */
  moved: Partial<Record<Move, [number, number]>>;
}

export const DEFAULT_SETUP: PrintSetup = { dateFormat: 'YYYYMMDD', company: false, number: false, dateMarks: false, moved: {} };

const key = (companyID: string, account: string) => `citus.cheque.print.${companyID}.${account}`;

export function loadSetup(companyID: string, account: string): PrintSetup {
  return { ...DEFAULT_SETUP, ...getJSON<Partial<PrintSetup>>(key(companyID, account), {}) };
}

export function saveSetup(companyID: string, account: string, s: PrintSetup) {
  setJSON(key(companyID, account), s);
}

/** A date's parts in the chosen order: "2026-12-24" → [["Y","2026"],["M","12"],["D","24"]]. */
export function dateParts(date: string, f: DateFormat): [string, string][] {
  const [y, m, d] = date.split('-');
  const Y: [string, string] = ['Y', y];
  const M: [string, string] = ['M', m];
  const D: [string, string] = ['D', d];
  return f === 'YYYYMMDD' ? [Y, M, D] : f === 'MMDDYYYY' ? [M, D, Y] : [D, M, Y];
}
