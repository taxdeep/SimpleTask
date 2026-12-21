import { useEffect, useMemo, useState } from 'react';
import type { ComboOption } from '../components/Combobox';
import { myCompanies } from './api';

/** Known currency names, per UI language. */
const NAMES: Record<string, { zh: string; en: string }> = {
  CAD: { zh: '加元', en: 'Canadian dollar' },
  USD: { zh: '美元', en: 'US dollar' },
  EUR: { zh: '欧元', en: 'Euro' },
  GBP: { zh: '英镑', en: 'Pound sterling' },
  CNY: { zh: '人民币', en: 'Chinese yuan' },
  HKD: { zh: '港币', en: 'Hong Kong dollar' },
  JPY: { zh: '日元', en: 'Japanese yen' },
  AUD: { zh: '澳元', en: 'Australian dollar' },
  MXN: { zh: '墨西哥比索', en: 'Mexican peso' },
  CHF: { zh: '瑞士法郎', en: 'Swiss franc' },
  SGD: { zh: '新加坡元', en: 'Singapore dollar' },
};

/** Options for the given currency codes (all known ones when omitted), with
 *  the name in the UI language as hint; the other language's name is still
 *  searchable. */
export function currencyChoices(lang: 'zh' | 'en', codes?: string[]): ComboOption[] {
  const list = codes && codes.length ? codes : Object.keys(NAMES);
  return list.map((c) => {
    const n = NAMES[c];
    return {
      value: c,
      label: c,
      hint: n ? n[lang] : undefined,
      keywords: n ? (lang === 'zh' ? n.en : n.zh) : undefined,
    };
  });
}

/**
 * Suggestions for free-text currency inputs (English hint, Chinese names
 * searchable). Prefer currencyChoices / useCompanyCurrencies, which follow the
 * UI language and the company's enabled currencies.
 */
export const currencyOptions: ComboOption[] = currencyChoices('en');

/** Normalise a typed currency code. */
export function normCurrency(v: string): string {
  return v.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 3);
}

/**
 * The currencies a company may transact in: its base currency first, then the
 * foreign currencies enabled under Company › Currencies. `loaded` turns true
 * once the company has been read.
 */
export function useCompanyCurrencies(companyID: string): { base: string; codes: string[]; loaded: boolean } {
  const [state, setState] = useState<{ base: string; allowed: string[]; loaded: boolean }>({
    base: 'CAD',
    allowed: [],
    loaded: false,
  });
  useEffect(() => {
    let live = true;
    myCompanies()
      .then((r) => {
        const c = (r.companies ?? []).find((x) => x.ID === companyID);
        if (!live || !c) return;
        setState({ base: c.BaseCurrency || 'CAD', allowed: c.AllowedCurrencies ?? [], loaded: true });
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [companyID]);
  const codes = useMemo(
    () => [state.base, ...state.allowed.filter((c) => c && c !== state.base)],
    [state.base, state.allowed],
  );
  return { base: state.base, codes, loaded: state.loaded };
}
