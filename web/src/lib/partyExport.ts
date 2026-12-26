import type { DocKind, Mod } from './docs';
import { allocState, docState } from './docState.ts';
import type { Cell, Sheet, SheetRow } from './exportSheet';
import type { TKey } from './i18n';
import { toUnits } from './money.ts';
import type { PartyRow } from './parties';
import { daysLate, matches, runningBalance, type PartyDoc } from './partyActivity.ts';

/**
 * The lists of customers and vendors, and of one party's transactions and open
 * items, as tables to print and export. `all`: for a workbook or CSV, with
 * more columns than fit on paper. Amounts always have their currency beside
 * them, and totals are per currency.
 */
export interface ExportText {
  mod: Mod;
  t: (key: TKey) => string;
  /** useDocText's: wording of the documents. */
  m: (key: `one.${DocKind}` | 'total' | 'memo') => string;
}
type Table = Pick<Sheet, 'columns' | 'rows'>;

const money = (u: bigint): Cell => ({ money: u });
const day = (d: string): Cell => (d ? { date: d } : '');
/** An address or a note on one line. */
const flat = (s: string) => s.trim().replace(/\s*[\r\n]+\s*/g, ', ');

/** Sums per currency, as the table's last rows. `blank`: cells between the label and the currency. */
class Totals {
  private by = new Map<string, bigint[]>();
  add(currency: string, ...amounts: bigint[]) {
    const s = this.by.get(currency);
    this.by.set(currency, amounts.map((a, i) => a + (s?.[i] ?? 0n)));
  }
  rows(label: string, blank: number, after: (sums: bigint[]) => Cell[] = (s) => s.map(money)): SheetRow[] {
    return [...this.by.keys()].sort().map((c, i) => ({
      bold: true, total: i === 0, cells: [label, ...Array<Cell>(blank).fill(''), c, ...after(this.by.get(c)!)],
    }));
  }
}

/** One row per party and currency: what it owes in another currency is a row of its own. */
export function partyListTable(parties: PartyRow[], all: boolean, { mod, t }: ExportText): Table {
  const sums = new Totals();
  const limit = all && mod === 'ar';
  const columns = [
    t('party.name'), t('party.contact'), t('party.phone'), t('party.email'),
    ...(all ? [t('party.billing'), t('party.shipping'), t('party.taxNo')] : []),
    t('party.termsDays'),
    ...(all ? [t('party.notes')] : []),
    ...(limit ? [t('party.limit')] : []),
    t('party.currency'), t(`party.balance.${mod}`), t('party.overdue'),
  ];
  const rows = parties.flatMap((p) => [p, ...p.others].map((x): SheetRow => {
    const balance = toUnits(x.balance);
    const overdue = toUnits(x.overdue);
    sums.add(x.currency, balance, overdue);
    return { cells: [
      p.name, p.contact_name, p.phone, p.email,
      ...(all ? [flat(p.address), flat(p.shipping_address), p.tax_reg_no] : []),
      p.payment_terms_days === null ? '' : { int: p.payment_terms_days },
      ...(all ? [flat(p.notes)] : []),
      // The limit is in the party's own currency.
      ...(limit ? [x === p && p.credit_limit !== null ? money(toUnits(p.credit_limit)) : ''] : []),
      x.currency, money(balance), money(overdue),
    ] };
  }));
  return { columns, rows: [...rows, ...sums.rows(t('common.total'), columns.length - 4)] };
}

/**
 * The transactions as the page lists them. Void documents have no amounts, so
 * a column adds up; the balance is left out when some rows are filtered away.
 */
export function activityTable(docs: PartyDoc[], kind: DocKind | '', q: string, all: boolean, { mod, t, m }: ExportText): Table {
  const running = !kind && !q.trim();
  const after = runningBalance(docs);
  const sums = new Totals();
  const columns = [
    t('doc.date'), t('party.type'), t('party.docNo'),
    ...(all ? [t('party.reference'), m('memo')] : [t('party.refMemo')]),
    t('doc.status'), t('party.currency'), t('ledger.debit'), t('ledger.credit'),
    ...(running ? [t('party.balance')] : []),
  ];
  const rows = docs.filter((r) => (!kind || r.kind === kind) && matches(r, q)).map((r): SheetRow => {
    const isVoid = r.status === 'void';
    const debit = (r.kind === 'docs') === (mod === 'ar');
    const amount = toUnits(r.total);
    if (!isVoid) sums.add(r.currency, debit ? amount : 0n, debit ? 0n : amount);
    const state = r.kind === 'docs' ? docState(r.status) : allocState(r.status, r.total, r.left);
    return { cells: [
      day(r.date), m(`one.${r.kind}`), r.no, ...note(r, all),
      state.key ? t(state.key) : r.status, r.currency,
      debit && !isVoid ? money(amount) : '', !debit && !isVoid ? money(amount) : '',
      ...(running ? [isVoid ? '' : money(after.get(r.id) ?? 0n)] : []),
    ] };
  });
  const owed = ([debit, credit]: bigint[]) => (mod === 'ar' ? debit - credit : credit - debit);
  return { columns, rows: [...rows, ...sums.rows(t('common.total'), all ? 5 : 4, (s) => [...s.map(money), ...(running ? [money(owed(s))] : [])])] };
}

/** What is open as the page lists it; payments and credits not applied yet are negative. */
export function openTable(docs: PartyDoc[], late: boolean, today: string, all: boolean, { t, m }: ExportText): Table {
  const sums = new Totals();
  const columns = [
    t('party.type'), t('party.docNo'), t('doc.date'), t('doc.due'), t('cst.doc.late'),
    ...(all ? [t('party.reference'), m('memo')] : [t('party.refMemo')]),
    t('party.currency'), m('total'), t('party.balance'),
  ];
  const rows = docs.filter((r) => !late || daysLate(r, today) > 0).map((r): SheetRow => {
    const sign = r.kind === 'docs' ? 1n : -1n;
    const left = sign * toUnits(r.left);
    const days = daysLate(r, today);
    sums.add(r.currency, left);
    return { cells: [
      m(`one.${r.kind}`), r.no, day(r.date), day(r.due_date), days > 0 ? { int: days } : '', ...note(r, all),
      r.currency, money(sign * toUnits(r.total)), money(left),
    ] };
  });
  return { columns, rows: [...rows, ...sums.rows(t('common.total'), all ? 6 : 5, (s) => ['', ...s.map(money)])] };
}

const note = (r: PartyDoc, all: boolean): Cell[] =>
  all ? [flat(r.reference), flat(r.memo)] : [[r.reference, r.memo].filter(Boolean).join(' · ')];
