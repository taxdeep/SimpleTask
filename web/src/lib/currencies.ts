import type { ComboOption } from '../components/Combobox';

/**
 * Suggestions for currency inputs. These are only hints: currency fields use
 * the Combobox in free-text mode, so any ISO 4217 code can still be typed.
 */
export const currencyOptions: ComboOption[] = [
  { value: 'CAD', label: 'CAD', hint: '加元 Canadian dollar' },
  { value: 'USD', label: 'USD', hint: '美元 US dollar' },
  { value: 'EUR', label: 'EUR', hint: '欧元 Euro' },
  { value: 'GBP', label: 'GBP', hint: '英镑 Pound sterling' },
  { value: 'CNY', label: 'CNY', hint: '人民币 Chinese yuan' },
  { value: 'HKD', label: 'HKD', hint: '港币 Hong Kong dollar' },
  { value: 'JPY', label: 'JPY', hint: '日元 Japanese yen' },
  { value: 'AUD', label: 'AUD', hint: '澳元 Australian dollar' },
  { value: 'MXN', label: 'MXN', hint: '墨西哥比索 Mexican peso' },
  { value: 'CHF', label: 'CHF', hint: '瑞士法郎 Swiss franc' },
  { value: 'SGD', label: 'SGD', hint: '新加坡元 Singapore dollar' },
];

/** Normalise a typed currency code. */
export function normCurrency(v: string): string {
  return v.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 3);
}
