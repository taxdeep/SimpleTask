import { useCallback, useEffect, useState } from 'react';
import { json, request } from './api';
import type { DocEntry } from './docs';

/** An account cheques are drawn on. */
export interface ChequeBook {
  /** GL code. */
  account: string;
  name: string;
  currency: string;
  is_active: boolean;
  /** The next number in full ("000356"), "" before the first cheque. */
  next: string;
  used: number;
  voids: number;
}

/** One line of an account's cheque register. */
export interface Cheque {
  id: string;
  number: string;
  date: string;
  source: 'ap' | 'bank' | 'payroll' | 'spoiled';
  /** The payment, bank transaction or pay run. */
  doc_id: string;
  /** The entry taking it out of the account, "" when there is none yet. */
  entry_id: string;
  payee: string;
  /** "" for spoiled cheques and pay cheques. */
  amount: string;
  currency: string;
  memo: string;
  status: 'issued' | 'void';
  cleared: boolean;
}

const at = (companyID: string) => `/c/${companyID}/cheques`;

export const listChequeBooks = (companyID: string): Promise<ChequeBook[]> => request(`${at(companyID)}/books`);
export const setNextCheque = (companyID: string, account: string, next: string): Promise<ChequeBook[]> =>
  request(`${at(companyID)}/books/${encodeURIComponent(account)}`, json('PUT', { next }));
export const listCheques = (companyID: string, q: { account: string; q: string; status: string; limit: number }): Promise<{ items: Cheque[]; total: number }> =>
  request(`${at(companyID)}?${new URLSearchParams({ ...q, limit: String(q.limit) })}`);
export const spoilCheque = (companyID: string, input: { account: string; number: string; date: string; memo: string }): Promise<void> =>
  request(`${at(companyID)}/spoiled`, json('POST', input));
/** Make the number of a void cheque usable again. */
export const releaseCheque = (companyID: string, id: string): Promise<void> => request(`${at(companyID)}/${id}`, json('DELETE'));

/** The cheque books, for suggesting numbers; without them nothing is suggested. */
export function useChequeBooks(companyID: string): { books: ChequeBook[]; reload: () => void } {
  const [books, setBooks] = useState<ChequeBook[]>([]);
  const reload = useCallback(() => {
    if (companyID) listChequeBooks(companyID).then((b) => setBooks(b ?? [])).catch(() => {});
  }, [companyID]);
  useEffect(reload, [reload]);
  return { books, reload };
}

export const nextCheque = (books: ChequeBook[], account: string): string => books.find((b) => b.account === account)?.next ?? '';

/** A cheque written on the bank side; amounts are positive. */
export interface WrittenCheque {
  id: string;
  /** The bank entry's own number, BNK-000001. */
  doc_no: string;
  number: string;
  date: string;
  status: 'posted' | 'void';
  cleared: boolean;
  account_id: string;
  account_code: string;
  account_name: string;
  currency: string;
  /** "" for a name typed in once. */
  payee_id: string;
  payee: string;
  memo: string;
  /** Whether the line amounts include their tax. */
  tax_included: boolean;
  /** "" when the tax was not recorded (entered on the bank page). */
  subtotal: string;
  total: string;
  lines: { account_code: string; account_name: string; description: string; tax_code: string; amount: string }[];
  taxes: { code: string; name: string; amount: string; recoverable: string }[];
  created_by_name: string;
  /** Base currency per unit; "" when it has no entry. */
  exchange_rate?: string;
}

export interface ChequeInput {
  account_id: string;
  date: string;
  payee_id: string;
  payee: string;
  cheque_no: string;
  memo: string;
  tax_included: boolean;
  lines: { account_code: string; description: string; amount: string; tax_code: string }[];
  tax_overrides: { code: string; amount: string }[];
  /** Left out: the published rate of the date. */
  exchange_rate?: string;
  idempotency_key: string;
}

/** What is printed on a voucher cheque. */
export interface ChequePrint {
  number: string;
  date: string;
  status: 'issued' | 'void';
  amount: string;
  currency: string;
  memo: string;
  payee: string;
  payee_address: string;
  account: string;
  account_name: string;
  company: string;
  company_address: string;
  source: 'ap' | 'bank';
  items: { date: string; reference: string; description: string; original: string; amount: string }[];
}

const written = (companyID: string) => `/c/${companyID}/bank/cheques`;
export const writeCheque = (companyID: string, input: ChequeInput): Promise<WrittenCheque> => request(written(companyID), json('POST', input));
export const getCheque = (companyID: string, id: string): Promise<WrittenCheque> => request(`${written(companyID)}/${id}`);
export const getChequeEntries = async (companyID: string, id: string): Promise<DocEntry[]> =>
  (await request<{ entries: DocEntry[] }>(`${written(companyID)}/${id}/gl`)).entries;
/** The cheque of a vendor payment (ap) or of a bank entry (bank). */
export const getChequePrint = (companyID: string, source: 'ap' | 'bank', doc: string): Promise<ChequePrint> =>
  request(`${at(companyID)}/print?source=${source}&doc=${encodeURIComponent(doc)}`);
export const printPath = (companyID: string, source: 'ap' | 'bank', doc: string) => `/c/${companyID}/cheques/print?source=${source}&doc=${doc}`;
