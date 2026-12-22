import { useCallback, useEffect, useState } from 'react';
import { listChartAccounts } from './api';
import type { ChartAccount } from './types';
import type { ComboOption } from '../components/Combobox';

/**
 * The company's chart of accounts, for account pickers. `reload` reads it
 * again (after an account was added elsewhere).
 */
export function useChartAccounts(companyID: string): { accounts: ChartAccount[]; reload: () => void } {
  const [accounts, setAccounts] = useState<ChartAccount[]>([]);
  const reload = useCallback(() => {
    if (!companyID) return;
    listChartAccounts(companyID).then((x) => setAccounts(x ?? [])).catch(() => {});
  }, [companyID]);
  useEffect(() => { reload(); }, [reload]);
  return { accounts, reload };
}

/** What a picker offers; every field is optional. */
export interface AccountFilter {
  /** Only these account types. */
  types?: ChartAccount['type'][];
  /**
   * The currency of the amounts posted. With base set, a base-currency
   * account takes any currency and a foreign account only its own (the
   * server's rule); without it, currency is not checked.
   */
  currency?: string;
  base?: string;
  /** Also offer bank accounts (control module "bank"); default true. */
  bank?: boolean;
}

/**
 * Accounts a document or entry line may post to (COA audit D15): active,
 * postable, not an AR / AP control account, and kept in a currency the
 * amounts can go to. The same rules the server checks, so a picker never
 * offers an account the post would refuse.
 */
export function postableAccounts(accounts: ChartAccount[], f: AccountFilter = {}): ChartAccount[] {
  const bank = f.bank ?? true;
  return accounts.filter((a) => {
    if (!a.is_active || !a.is_postable) return false;
    if (a.control_module && !(bank && a.control_module === 'bank')) return false;
    if (f.types && !f.types.includes(a.type)) return false;
    if (f.base && f.currency) {
      if (a.currency !== f.base && a.currency !== f.currency) return false;
    }
    return true;
  });
}

/** Picker options for postableAccounts: "1010 · Bank", the currency as a hint when it is not the base. */
export function postableOptions(accounts: ChartAccount[], f: AccountFilter = {}): ComboOption[] {
  return postableAccounts(accounts, f).map((a) => ({
    value: a.code,
    label: `${a.code} · ${a.name}`,
    hint: f.base && a.currency !== f.base ? a.currency : undefined,
    keywords: a.type,
  }));
}

/**
 * Cash and bank accounts a receipt or payment may go through (bank plan
 * B8): bank accounts, the default cash and undeposited funds accounts, and
 * other plain asset accounts in the cash block 1000–1099, in a currency the
 * amounts can go to.
 */
export function cashAccounts(accounts: ChartAccount[], currency: string, base: string): ChartAccount[] {
  return postableAccounts(accounts, { types: ['asset'], currency, base }).filter((a) =>
    a.control_module === 'bank'
    || (a.roles ?? []).some((r) => r === 'default_cash' || r === 'undeposited_funds')
    || /^10\d\d$/.test(a.code));
}

/**
 * Accounts a payment (AP) may be made from: the cash and bank accounts of
 * cashAccounts, and credit cards (liability accounts of the bank module):
 * paying a bill by card moves the debt from the vendor to the card.
 */
export function payFromAccounts(accounts: ChartAccount[], currency: string, base: string): ChartAccount[] {
  const cards = postableAccounts(accounts, { types: ['liability'], currency, base })
    .filter((a) => a.control_module === 'bank');
  return [...cashAccounts(accounts, currency, base), ...cards];
}

/** The account playing a system role, by code ('' when none is loaded). */
export function roleAccount(accounts: ChartAccount[], role: string): string {
  return accounts.find((a) => (a.roles ?? []).includes(role))?.code ?? '';
}
