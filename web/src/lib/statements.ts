import { request } from './api';
import type { CustomerStatement, StatementBalance } from './statementPdf';

/** The customers that owe, or are owed, something at the end of a day, by name. */
export const statementBalances = (companyID: string, to: string): Promise<StatementBalance[]> =>
  request(`/c/${companyID}/ar/statements?to=${to}`);

export const getStatement = (companyID: string, party: string, from: string, to: string): Promise<CustomerStatement> =>
  request(`/c/${companyID}/ar/statements/${party}?from=${from}&to=${to}`);

/** What of the A/R settings the statements use. */
export interface StatementNote {
  statement_note: string;
  version: number;
}

export const getStatementNote = (companyID: string): Promise<StatementNote> => request(`/c/${companyID}/ar/settings`);

export const putStatementNote = (companyID: string, s: StatementNote): Promise<StatementNote> =>
  request(`/c/${companyID}/ar/settings`, { method: 'PUT', body: JSON.stringify({ statement_note: s.statement_note, version: s.version }) });
