import { json, request } from './api';

// Statements uploaded for posting (modules/intake). Amounts are signed from
// the ledger's side: money into the account is positive, a card purchase
// negative, and what a card owes is a negative balance.

export type DocStatus = 'queued' | 'reading' | 'mapping' | 'review' | 'done' | 'failed';
export type LineStatus = 'pending' | 'posted' | 'existing' | 'duplicate' | 'skipped';
export type LineAction = 'entry' | 'receipt' | 'payment' | 'transfer' | 'deposit';

/** Which column of a CSV file is what; -1 = there is none. */
export interface CsvLayout {
  delimiter: string;
  /** The first row with a transaction, from 0. */
  first_row: number;
  date: number;
  date_format: string;
  text: number[];
  amount: number;
  out: number;
  in: number;
  balance: number;
  cheque: number;
  /** Money out is written as a positive amount. */
  flip: boolean;
  set: boolean;
}

export const DATE_FORMATS = [
  'YYYY-MM-DD', 'YYYY/MM/DD', 'YYYYMMDD', 'MM/DD/YYYY', 'DD/MM/YYYY', 'MM-DD-YYYY', 'DD-MM-YYYY', 'DD.MM.YYYY',
  'MM/DD/YY', 'DD/MM/YY', 'DD Mon YYYY', 'Mon DD, YYYY', 'DD-Mon-YYYY', 'DD-Mon-YY',
];

export interface IntakeDoc {
  id: string;
  file_name: string;
  mime_type: string;
  size: number;
  status: DocStatus;
  error_code: string;
  error_detail: string;
  source: '' | 'csv' | 'ofx' | 'pdf_text' | 'pdf_scan' | 'image';
  account_id: string;
  /** Last digits of the account number on the statement. */
  account_hint: string;
  bank_name: string;
  currency: string;
  pages: number;
  period_start: string;
  period_end: string;
  opening: string | null;
  closing: string | null;
  layout: CsvLayout | null;
  created_at: string;
  counts: Partial<Record<LineStatus, number>>;
}

export interface IntakeSplit { account: string; amount: string; tax_code: string; memo: string }
export interface IntakeSettle { doc_id: string; number: string; amount: string }

export interface IntakeLine {
  id: string;
  line_no: number;
  page: number;
  date: string;
  description: string;
  amount: string;
  balance: string | null;
  cheque_no: string;
  status: LineStatus;
  action: LineAction;
  account_code: string;
  tax_code: string;
  splits: IntakeSplit[] | null;
  party_id: string;
  settle: IntakeSettle[] | null;
  receipt_lines: string[] | null;
  other_account_id: string;
  suggested_by: '' | 'rule' | 'ai' | 'match' | 'user';
  /** Why a person should look at it before it is posted. */
  reasons: string[] | null;
  ticked: boolean;
  edited: boolean;
  force_new: boolean;
  ledger_entry_id: string;
  ledger_label: string;
  duplicate_of: string;
  duplicate_file: string;
  duplicate_doc: string;
  posted_kind: string;
  posted_id: string;
  posted_no: string;
  error_code: string;
  error_text: string;
}

export interface IntakeReview extends IntakeDoc {
  account: { id: string; name: string; currency: string; gl_code: string; card: boolean; active: boolean } | null;
  lines: IntakeLine[] | null;
  /** What the lines miss to get from the opening to the closing balance; null: unknown. */
  difference: string | null;
  warnings: string[];
  /** The first rows of a CSV file. */
  rows?: string[][];
}

/** What a person changes of a line; what is left out stays. */
export type LineEdit = Partial<Pick<IntakeLine,
  'date' | 'description' | 'amount' | 'action' | 'account_code' | 'tax_code' | 'party_id' | 'other_account_id' | 'force_new'>> & {
  splits?: IntakeSplit[];
  settle?: IntakeSettle[];
  receipt_lines?: string[];
  skip?: boolean;
  /** Back to the proposal. */
  reset?: boolean;
};

export interface IntakeOverview {
  /** The server has a folder for uploaded files. */
  storage: boolean;
  pdf_tools: boolean;
  /** Why PDFs and pictures cannot be read now ("ai.off"); empty: they can. */
  read: string;
  /** Why no accounts are proposed; empty: they are. */
  suggest: string;
}

export interface LineChoices {
  docs: { id: string; number: string; ref: string; party_id: string; party: string; date: string; balance: string }[];
  receipts: { line_id: string; date: string; party: string; memo: string; amount: string }[];
}

export interface Outcome {
  done: number;
  failed: { line_id: string; code: string; text: string }[] | null;
  review: IntakeReview;
}

const at = (c: string, path: string) => `/c/${c}/intake${path}`;

export const intakeOverview = (c: string): Promise<IntakeOverview> => request(at(c, '/overview'));

export const listIntake = (c: string): Promise<IntakeDoc[]> => request(at(c, '/documents'));
export function uploadIntake(c: string, file: File, accountID = ''): Promise<{ id: string }> {
  const body = new FormData();
  if (accountID) body.append('account_id', accountID);
  body.append('file', file); // last: the server reads the parts in order
  return request(at(c, '/documents'), { method: 'POST', body });
}
export const getIntake = (c: string, id: string): Promise<IntakeReview> => request(at(c, `/documents/${id}`));
/** Checks the document against the books as they are now. */
export const refreshIntake = (c: string, id: string): Promise<IntakeReview> =>
  request(at(c, `/documents/${id}/refresh`), { method: 'POST' });
export const setIntakeHeader = (c: string, id: string, h: { account_id?: string; opening?: string; closing?: string }): Promise<IntakeReview> =>
  request(at(c, `/documents/${id}`), json('PUT', h));
export const setIntakeLayout = (c: string, id: string, l: CsvLayout): Promise<unknown> =>
  request(at(c, `/documents/${id}/layout`), json('PUT', l));
export const retryIntake = (c: string, id: string): Promise<unknown> => request(at(c, `/documents/${id}/retry`), { method: 'POST' });
export const discardIntake = (c: string, id: string): Promise<unknown> => request(at(c, `/documents/${id}`), { method: 'DELETE' });
export const intakeFileURL = (c: string, id: string, download = false) => `/api${at(c, `/documents/${id}/file`)}${download ? '?download=1' : ''}`;

export const addIntakeLine = (c: string, id: string, l: { date: string; description: string; amount: string }): Promise<IntakeReview> =>
  request(at(c, `/documents/${id}/lines`), json('POST', l));
export const editIntakeLine = (c: string, line: string, e: LineEdit): Promise<IntakeReview> =>
  request(at(c, `/lines/${line}`), json('PATCH', e));
export const deleteIntakeLine = (c: string, line: string): Promise<IntakeReview> => request(at(c, `/lines/${line}`), { method: 'DELETE' });
export const tickIntake = (c: string, id: string, line_ids: string[], ticked: boolean): Promise<unknown> =>
  request(at(c, `/documents/${id}/ticks`), json('POST', { line_ids, ticked }));
export const lineChoices = (c: string, line: string): Promise<LineChoices> => request(at(c, `/lines/${line}/choices`));
export const postIntake = (c: string, id: string, line_ids: string[]): Promise<Outcome> =>
  request(at(c, `/documents/${id}/post`), json('POST', { line_ids }));
/** Takes posted lines back; none given = all of the document. */
export const undoIntake = (c: string, id: string, line_ids: string[] = []): Promise<Outcome> =>
  request(at(c, `/documents/${id}/undo`), json('POST', { line_ids }));

/** The documents an entry came from or was matched with. */
export const entrySources = (c: string, entry: string): Promise<{ document_id: string; file_name: string; page: number }[]> =>
  request(at(c, `/entries/${entry}/sources`));

export type MerchantWay = 'in' | 'out';

/** What is remembered for money to (out) or from (in) a merchant. */
export interface MerchantRule {
  merchant: string;
  direction: MerchantWay;
  account_code: string;
  tax_code: string;
  uses: number;
  source: 'approved' | 'manual' | 'books';
  updated_at: string;
  /** False: the account can no longer be booked to, so the rule rests. */
  usable: boolean;
}

export interface MerchantMemory {
  rules: MerchantRule[];
  /** Other spellings, and the merchant whose rules they follow. */
  names: { alias: string; merchant: string }[];
}

/** A rule that earlier entries made by hand suggest. */
export interface MerchantCandidate {
  merchant: string;
  direction: MerchantWay;
  account_code: string;
  tax_code: string;
  /** Booked this way, out of all that were booked. */
  count: number;
  total: number;
  last: string;
  example: string;
  /** The name is as the bank prints it, not as somebody typed it. */
  printed: boolean;
}

type RuleInput = Pick<MerchantRule, 'merchant' | 'direction' | 'account_code' | 'tax_code'>;
const q = (v: Record<string, string>) => `?${new URLSearchParams(v)}`;

export const merchantMemory = (c: string): Promise<MerchantMemory> => request(at(c, '/merchants'));
export const saveMerchantRule = (c: string, r: RuleInput): Promise<MerchantMemory> => request(at(c, '/merchants'), json('PUT', r));
export const deleteMerchantRule = (c: string, merchant: string, direction: MerchantWay): Promise<MerchantMemory> =>
  request(at(c, `/merchants${q({ merchant, direction })}`), { method: 'DELETE' });
/** Makes one merchant another spelling of a second one. */
export const mergeMerchants = (c: string, from: string, into: string): Promise<MerchantMemory> =>
  request(at(c, '/merchants/merge'), json('POST', { from, into }));
export const splitMerchantName = (c: string, alias: string): Promise<MerchantMemory> =>
  request(at(c, `/merchants/names${q({ alias })}`), { method: 'DELETE' });
export const merchantCandidates = (c: string): Promise<MerchantCandidate[]> => request(at(c, '/merchants/booked'));
export const adoptMerchants = (c: string, rules: (RuleInput & { from: string })[]): Promise<{ added: number; memory: MerchantMemory }> =>
  request(at(c, '/merchants/booked'), json('POST', { rules }));

/** The document is still being read. */
export const isReading = (s: DocStatus) => s === 'queued' || s === 'reading';
/** What keeps a line from being posted at all, not just worth a look. */
const BLOCKING = ['no_account', 'incomplete', 'split_mismatch', 'period_closed', 'no_bank_account'];
export const isBlocked = (l: IntakeLine) => (l.reasons ?? []).some((r) => BLOCKING.includes(r));
