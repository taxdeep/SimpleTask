import type { JournalEntry, JournalEntryDetail } from './api';
import type { TKey } from './i18n';

/** Labels of the modules that post entries; others show their raw name. */
export const MODULE_LABEL: Record<string, TKey> = {
  ar: 'journal.src.ar',
  ap: 'journal.src.ap',
  bank: 'journal.src.bank',
  payroll: 'journal.src.payroll',
  fx: 'journal.src.fx',
};

/** Whether the entry was typed in by hand (or reverses one that was). */
export const isManual = (e: JournalEntry) => e.source_module === 'gl' || e.source_module === '';

/** Where an entry came from, for display. */
export function entrySource(e: JournalEntry, t: (k: TKey) => string): string {
  if (isManual(e)) {
    if (e.entry_type === 'reversal') return t('journal.src.reversal');
    if (e.source_id === 'month-end') return t('journal.src.monthEnd');
    if (e.source_id === 'year-end') return t('journal.src.yearEnd');
    return t('journal.src.manual');
  }
  const key = MODULE_LABEL[e.source_module];
  return key ? t(key) : e.source_module;
}

/** The number of the document that posted (or by its voiding reversed) the entry; "" when it has none. */
export function sourceNo(e: { source_module: string; source_id: string }): string {
  if (e.source_module === 'gl' || e.source_module === '') return '';
  const no = e.source_id.replace(/^void /, '');
  return /^[0-9a-f]{8}-[0-9a-f-]{27}$/i.test(no) ? '' : no;
}

/**
 * Whether the entry screen can hold this entry's content (to copy or correct
 * it): typed in by hand, of a type a user may post, in a single currency.
 */
export function isEditableContent(d: JournalEntryDetail): boolean {
  return isManual(d) && ['normal', 'adjusting', 'opening'].includes(d.entry_type)
    && new Set(d.lines.map((l) => `${l.currency}|${l.rate}`)).size === 1;
}

/** "JE-2026-00128": entry numbers restart every fiscal year. */
export const entryNo = (e: { fiscal_year: number; entry_no: number | string }) => `JE-${e.fiscal_year}-${String(e.entry_no).padStart(5, '0')}`;

/** An entry that reverses, corrects or replaces another, as a number. */
export const linkedNo = (e: JournalEntry, link: 'reverses' | 'reversed_by' | 'corrects' | 'corrected_by') =>
  entryNo({ fiscal_year: e[`${link}_year`], entry_no: e[`${link}_no`] });
