import type { BalanceRow, Party } from './types';
import type { TaxCode } from './api';
import type { ComboOption } from '../components/Combobox';

/**
 * Picker options for customers / vendors. The label is the name plus a type
 * marker for a `both` contact (which appears in BOTH the customer and vendor
 * pickers); the email is shown as a dimmed hint so two contacts with the same
 * name are still distinguishable. Phone and tax number are searchable too.
 */
export function partyOptions(parties: Party[], bothMark = '（客户+供应商）'): ComboOption[] {
  return parties.map((p) => ({
    value: p.id,
    label: p.type === 'both' ? `${p.name}${bothMark}` : p.name,
    hint: p.email || undefined,
    keywords: [p.phone, p.tax_reg_no].filter(Boolean).join(' '),
  }));
}

/** Picker options for GL accounts: "4000 · Sales", searchable by code or name. */
export function accountOptions(
  rows: Pick<BalanceRow, 'AccountCode' | 'AccountName' | 'AccountType' | 'Computed'>[],
): ComboOption[] {
  // Derived report rows (unclosed earnings) are not postable accounts.
  return rows.filter((a) => a.AccountCode && !a.Computed).map((a) => ({
    value: a.AccountCode,
    label: `${a.AccountCode} · ${a.AccountName}`,
    keywords: a.AccountType,
  }));
}

/** Picker options for tax codes: "GST5 · GST 5%", with the rate as a hint. */
export function taxOptions(codes: TaxCode[]): ComboOption[] {
  return codes.map((tc) => ({
    value: tc.code,
    label: `${tc.code} · ${tc.name}`,
    hint: tc.jurisdiction || undefined,
    keywords: tc.tax_type,
  }));
}
