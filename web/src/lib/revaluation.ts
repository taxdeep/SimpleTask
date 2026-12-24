import { json, request } from './api';
import { toUnits } from './money';

/** One open document behind a receivable or payable line. */
export interface RevalDoc {
  id: string;
  type: 'invoice' | 'credit' | 'receipt' | 'bill' | 'vcredit' | 'payment';
  number: string;
  date: string;
  party: string;
  open: string;
  book: string;
  value: string;
  gain: string;
}

/** One foreign balance; amounts are debit positive, so gain is the effect on profit. */
export interface RevalLine {
  /** "1200:USD" */
  key: string;
  scope: 'account' | 'ar' | 'ap';
  account_code: string;
  account_name: string;
  currency: string;
  foreign: string;
  book: string;
  /** "" while no rate is known. */
  rate: string;
  /** The day the rate was published for, "" for one typed in. */
  rate_date: string;
  value: string;
  gain: string;
  /** The foreign balance is zero and only a base amount is left. */
  residual: boolean;
  included: boolean;
  documents: RevalDoc[] | null;
}

export interface RevalPreview {
  date: string;
  reversal_date: string;
  base: string;
  lines: RevalLine[];
  undeposited: { currency: string; amount: string }[] | null;
  /** The run already posted for the date, "" for none. */
  existing: string;
  /** Error code of what stops it from being posted now. */
  problem: '' | 'fx.period_not_open' | 'fx.next_period_not_open';
}

export interface RevalRun {
  id: string;
  date: string;
  status: 'active' | 'undone';
  unrealized: string;
  residual: string;
  entry_id: string;
  reversal_entry_id: string;
  residual_entry_id: string;
  created_at: string;
  created_by_name: string;
  undone_at: string;
  /** The books of the date have changed since. */
  stale: boolean;
  base: string;
  lines?: RevalLine[];
}

const at = (companyID: string) => `/c/${companyID}/fx/revaluations`;

export const listRevaluations = (companyID: string): Promise<RevalRun[]> => request(at(companyID));
export const getRevaluation = (companyID: string, id: string): Promise<RevalRun> => request(`${at(companyID)}/${id}`);
export function previewRevaluation(companyID: string, date: string, rates: Record<string, string>): Promise<RevalPreview> {
  const q = new URLSearchParams({ date });
  for (const [cur, rate] of Object.entries(rates)) q.append('rate', `${cur}:${rate}`);
  return request(`${at(companyID)}/preview?${q}`);
}
export const postRevaluation = (companyID: string, input: {
  date: string;
  rates: Record<string, string>;
  /** Line keys. */
  include: string[];
  exclude: string[];
  /** The total difference on the screen: refused when the books changed since. */
  expected: string;
}): Promise<RevalRun> => request(at(companyID), json('POST', input));
export const undoRevaluation = (companyID: string, id: string): Promise<RevalRun> => request(`${at(companyID)}/${id}/undo`, json('POST'));

/** What a month-end close should remind of: foreign balances not revalued, or revalued before the books changed. */
export async function revaluationDue(companyID: string, date: string): Promise<'' | 'needed' | 'stale'> {
  const c = await request<{ needed: boolean; stale: boolean }>(`${at(companyID)}/check?date=${date}`);
  return c.stale ? 'stale' : c.needed ? 'needed' : '';
}

export const sumGain = (lines: RevalLine[]) => lines.reduce((s, l) => s + toUnits(l.gain), 0n);
