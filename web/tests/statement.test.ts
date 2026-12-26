import { test } from 'node:test';
import assert from 'node:assert/strict';
import { statementsPdf, type CustomerStatement, type StatementOptions } from '../src/lib/statementPdf.ts';

const line = (i: number) => ({ kind: 'invoice' as const, number: `INV-${i}`, date: '2026-11-03', due_date: '2026-12-03', reference: '', debit: '10', credit: '0', balance: String(10 * i) });
const of = (name: string, n: number, currencies = ['CAD']): CustomerStatement => ({
  party: { id: name, name, contact_name: '', address: '3 Queen St\nToronto' },
  from: '2026-11-01', to: '2026-11-30',
  sections: currencies.map((currency) => ({
    currency, opening_balance: '0', debit: String(10 * n), credit: '0', closing_balance: String(10 * n),
    lines: Array.from({ length: n }, (_, i) => line(i + 1)),
    open_items: Array.from({ length: n }, (_, i) => ({ ...line(i + 1), total: '10', balance: '10', days_overdue: 0 })),
    aging: { current: String(10 * n), d1_30: '0', d31_60: '0', d61_90: '0', d90_plus: '0', unapplied: '0' },
  })),
});
const opts: StatementOptions = { company: { name: 'Our Co', address: '1 Main St', taxID: '123' }, type: 'activity', note: 'Thank you', t: (k) => (k === 'cst.doc.page' ? 'Page {i} of {n}' : k) };
const read = (list: CustomerStatement[], o = opts) => new TextDecoder().decode(statementsPdf(list, o));
const pages = (pdf: string) => [...pdf.matchAll(/stream\n([\s\S]*?)\nendstream/g)].map((m) => m[1]);

test('each customer starts on a new page, numbered from 1', () => {
  const p = pages(read([of('One', 2), of('Two', 90)]));
  assert.ok(p.length >= 3);
  assert.match(p[0], /\(One\)/);
  assert.match(p[0], /\(Page 1 of 1\)/);
  assert.match(p[1], /\(Two\)/);
  assert.match(p[1], new RegExp(`\\(Page 1 of ${p.length - 1}\\)`));
});

test('every line is there once, in the page, whatever the length', () => {
  for (const type of ['activity', 'open'] as const) {
    for (let n = 1; n < 80; n += 1) {
      const p = pages(read([of('Long', n)], { ...opts, type }));
      const all = p.join('\n');
      for (let i = 1; i <= n; i++) assert.equal(all.split(`(INV-${i})`).length, 2, `${type} ${n}: INV-${i}`);
      for (const m of all.matchAll(/1 0 0 1 (\S+) (\S+) Tm/g)) assert.ok(+m[1] >= 41 && +m[1] <= 571 && +m[2] >= 34 && +m[2] <= 760, `${type} ${n}: ${m[0]}`);
      // Nothing but the page number is below the last line.
      for (const x of p) assert.ok([...x.matchAll(/1 0 0 1 \S+ (\S+) Tm/g)].filter((m) => +m[1] < 56).length === 1, `${type} ${n}`);
    }
  }
});

test('a second currency has its own section', () => {
  const p = pages(read([of('Two of them', 1, ['CAD', 'USD'])])).join('');
  assert.match(p, /\(CAD 10\.00\)/);
  assert.match(p, /\(USD 10\.00\)/);
});
