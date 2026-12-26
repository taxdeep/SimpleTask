import assert from 'node:assert/strict';
import { test } from 'node:test';
import { plainUnits } from '../src/lib/money.ts';
import { runningBalance, sortActivity, type PartyDoc } from '../src/lib/partyActivity.ts';

const doc = (id: string, kind: PartyDoc['kind'], date: string, total: string, more: Partial<PartyDoc> = {}): PartyDoc => ({
  id, no: id, kind, date, total, currency: 'CAD', status: 'posted', party_id: '', party_name: '', due_date: '', reference: '', memo: '', used: '0', left: '0', ...more,
});

test('the balance after each document, each currency on its own', () => {
  const rows = sortActivity([
    doc('R1', 'payments', '2026-01-10', '400.0000'),
    doc('I9', 'docs', '2026-01-10', '1000.0000'),
    doc('I10', 'docs', '2026-01-10', '50.10'),
    doc('U1', 'docs', '2026-01-11', '200', { currency: 'USD' }),
    doc('X1', 'docs', '2026-01-12', '999', { status: 'void' }),
    doc('C1', 'credits', '2026-01-13', '700.10'),
  ]);
  assert.deepEqual(rows.map((r) => r.id), ['C1', 'X1', 'U1', 'R1', 'I10', 'I9']);
  const after = runningBalance(rows);
  assert.deepEqual(rows.map((r) => (after.has(r.id) ? plainUnits(after.get(r.id)!) : null)), ['-50.00', null, '200.00', '650.10', '1050.10', '1000.00']);
});
