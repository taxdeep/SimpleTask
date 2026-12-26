import assert from 'node:assert/strict';
import { test } from 'node:test';
import { toCsv, type Cell } from '../src/lib/exportSheet.ts';
import { plainUnits } from '../src/lib/money.ts';
import type { PartyRow } from '../src/lib/parties.ts';
import { sortActivity, type PartyDoc } from '../src/lib/partyActivity.ts';
import { activityTable, openTable, partyListTable, type ExportText } from '../src/lib/partyExport.ts';
import { readAll } from '../src/lib/readAll.ts';

const text = (mod: 'ar' | 'ap'): ExportText => ({ mod, t: (k) => k, m: (k) => k });
const show = (c: Cell) => (typeof c === 'string' ? c : 'money' in c ? plainUnits(c.money) : 'int' in c ? c.int : 'date' in c ? c.date : c.pct);
const table = (x: { columns: string[]; rows: { cells: Cell[] }[] }) => {
  for (const r of x.rows) assert.equal(r.cells.length, x.columns.length);
  return x.rows.map((r) => r.cells.map(show).join('|'));
};
const doc = (no: string, kind: PartyDoc['kind'], date: string, total: string, more: Partial<PartyDoc> = {}): PartyDoc => ({
  id: no, no, kind, date, total, currency: 'CAD', status: 'posted', party_id: '', party_name: '', due_date: '', reference: '', memo: '', used: '0', left: total, ...more,
});
const party = (more: Partial<PartyRow>): PartyRow => ({
  id: 'p', type: 'customer', name: 'Acme', contact_name: 'Kim', email: 'k@a.ca', phone: '+1 416 555-0100', is_active: true, payment_terms_days: 30,
  address: '3 Queen St\nToronto', shipping_address: '', tax_reg_no: '77RT', notes: '', currency: 'CAD', balance: '100', overdue: '40', unallocated: '0', credit_limit: '500', others: [], ...more,
});

test('parties: a row per currency, totals per currency', () => {
  const list = [party({ others: [{ currency: 'USD', balance: '7.5', overdue: '0' }] }), party({ id: 'q', name: 'Beta', payment_terms_days: null, credit_limit: null, balance: '-20', overdue: '0' })];
  assert.deepEqual(table(partyListTable(list, true, text('ar'))), [
    'Acme|Kim|+1 416 555-0100|k@a.ca|3 Queen St, Toronto||77RT|30||500.00|CAD|100.00|40.00',
    'Acme|Kim|+1 416 555-0100|k@a.ca|3 Queen St, Toronto||77RT|30|||USD|7.50|0.00',
    'Beta|Kim|+1 416 555-0100|k@a.ca|3 Queen St, Toronto||77RT||||CAD|-20.00|0.00',
    'common.total||||||||||CAD|80.00|40.00',
    'common.total||||||||||USD|7.50|0.00',
  ]);
  assert.ok(!partyListTable(list, true, text('ap')).columns.includes('party.limit'));
  assert.equal(table(partyListTable(list, false, text('ap')))[0], 'Acme|Kim|+1 416 555-0100|k@a.ca|30|CAD|100.00|40.00');
});

test('transactions: void ones have no amounts, the total row agrees with the balance', () => {
  const docs = sortActivity([
    doc('I1', 'docs', '2026-01-05', '1000', { memo: 'design' }), doc('I2', 'docs', '2026-01-06', '99', { status: 'void' }),
    doc('R1', 'payments', '2026-01-07', '400', { left: '0', reference: 'chq 7' }),
  ]);
  assert.deepEqual(table(activityTable(docs, '', '', true, text('ar'))), [
    '2026-01-07|one.payments|R1|chq 7||status.alloc.full|CAD||400.00|600.00',
    '2026-01-06|one.docs|I2|||status.void|CAD|||',
    '2026-01-05|one.docs|I1||design|status.doc.posted|CAD|1000.00||1000.00',
    'common.total||||||CAD|1000.00|400.00|600.00',
  ]);
  // A bill is a credit; what we owe is positive.
  assert.equal(table(activityTable(docs, '', '', false, text('ap'))).at(-1), 'common.total|||||CAD|400.00|1000.00|600.00');
  // Filtered: no balance.
  assert.deepEqual(table(activityTable(docs, '', '1,000', false, text('ar'))), ['2026-01-05|one.docs|I1|design|status.doc.posted|CAD|1000.00|', 'common.total|||||CAD|1000.00|0.00']);
  assert.equal(activityTable(docs, 'payments', '', false, text('ar')).rows.length, 2);
});

test('open items: days late, loose payments negative', () => {
  const docs = [doc('I1', 'docs', '2026-01-05', '1000', { due_date: '2026-02-04', left: '600' }), doc('I2', 'docs', '2026-02-01', '50', { due_date: '2026-03-01' }), doc('R1', 'payments', '2026-01-07', '400', { left: '30' })];
  assert.deepEqual(table(openTable(docs, false, '2026-02-10', true, text('ar'))), [
    'one.docs|I1|2026-01-05|2026-02-04|6|||CAD|1000.00|600.00', 'one.docs|I2|2026-02-01|2026-03-01||||CAD|50.00|50.00',
    'one.payments|R1|2026-01-07|||||CAD|-400.00|-30.00', 'common.total|||||||CAD||620.00',
  ]);
  assert.equal(table(openTable(docs, true, '2026-02-10', false, text('ar'))).at(-1), 'common.total||||||CAD||600.00');
});

test('all pages are read, a row on two of them once', async () => {
  const pages: Record<string, { items: { id: string }[]; next_cursor: string | null }> = { '': { items: [{ id: 'a' }, { id: 'b' }], next_cursor: '2' }, 2: { items: [{ id: 'b' }, { id: 'c' }], next_cursor: null } };
  assert.deepEqual((await readAll(async (c) => pages[c])).map((r) => r.id), ['a', 'b', 'c']);
});

test('CSV: names that look like formulas are text, phone numbers stay', () => {
  const csv = toCsv({ heading: [], columns: ['x'], rows: ['=1+1', '@SUM(A1)', '-2+cmd', '+1 (416) 555-0100', '-', 'A=B'].map((s) => ({ cells: [s] })) });
  assert.deepEqual(csv.trim().split('\r\n').slice(1), ["'=1+1", "'@SUM(A1)", "'-2+cmd", '+1 (416) 555-0100', '-', 'A=B']);
  assert.equal(toCsv({ heading: [], columns: ['x'], rows: [{ cells: [{ money: -10000n }] }, { cells: [{ int: 30 }] }] }).split('\r\n')[1], '-1.00');
});
