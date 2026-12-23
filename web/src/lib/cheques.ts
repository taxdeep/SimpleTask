import { useCallback, useEffect, useState } from 'react';
import { json, request } from './api';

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
