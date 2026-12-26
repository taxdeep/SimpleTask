import assert from 'node:assert/strict';
import { test } from 'node:test';
import { addMonths, currentFiscalYear } from '../src/lib/fiscalYear.ts';
import { compareRange, endOfMonth, fiscalYearStart, presetRange, shiftMonths, splitRange } from '../src/lib/reportPeriods.ts';

const APRIL = '2020-04-01';

test('the fiscal year of a day', () => {
  const at = (day: string, start?: string) => currentFiscalYear({ FiscalYearStart: start } as never, new Date(`${day}T12:00:00`));
  assert.equal(at('2026-12-16', '2025-04-01'), 2026);
  assert.equal(at('2026-03-31', '2025-04-01'), 2025);
  assert.equal(at('2026-04-01', '2025-04-01'), 2026);
  assert.equal(at('2026-02-15'), 2026);
  assert.equal(fiscalYearStart('2026-03-31', APRIL), '2025-04-01');
  assert.equal(fiscalYearStart('2026-04-01', APRIL), '2026-04-01');
});

test('a month later is never two months later', () => {
  assert.equal(addMonths('2026-01-31', 1), '2026-02-28');
  assert.equal(addMonths('2024-01-31', 1), '2024-02-29');
  assert.equal(addMonths('2026-12-15', 1), '2027-01-15');
  assert.equal(shiftMonths('2026-03-31', -1), '2026-02-28');
  assert.equal(endOfMonth('2028-02-03'), '2028-02-29');
});

test('presets follow the fiscal year', () => {
  assert.deepEqual(presetRange('this_quarter', '2026-05-20', APRIL), { from: '2026-04-01', to: '2026-06-30' });
  assert.deepEqual(presetRange('last_quarter', '2026-05-20', APRIL), { from: '2026-01-01', to: '2026-03-31' });
  assert.deepEqual(presetRange('last_year', '2026-05-20', APRIL), { from: '2025-04-01', to: '2026-03-31' });
  assert.deepEqual(presetRange('last_month', '2026-01-10'), { from: '2025-12-01', to: '2025-12-31' });
  assert.deepEqual(presetRange('last_12_months', '2026-12-31'), { from: '2026-01-01', to: '2026-12-31' });
});

test('columns cover the range without a gap or an overlap', () => {
  assert.deepEqual(splitRange({ from: '2026-01-15', to: '2026-03-10' }, 'month'), [
    { from: '2026-01-15', to: '2026-01-31' }, { from: '2026-02-01', to: '2026-02-28' }, { from: '2026-03-01', to: '2026-03-10' },
  ]);
  assert.equal(splitRange({ from: '2025-04-01', to: '2026-03-31' }, 'quarter', APRIL).length, 4);
  assert.deepEqual(splitRange({ from: '2026-01-01', to: '2026-12-31' }, 'year', APRIL), [
    { from: '2026-01-01', to: '2026-03-31' }, { from: '2026-04-01', to: '2026-12-31' },
  ]);
});

test('what a period is compared with', () => {
  const feb = { from: '2026-02-01', to: '2026-02-28' };
  assert.deepEqual(compareRange(feb, 'prev_period'), { from: '2026-01-01', to: '2026-01-31' });
  assert.deepEqual(compareRange({ from: '2024-02-01', to: '2024-02-29' }, 'prev_year'), { from: '2023-02-01', to: '2023-02-28' });
  assert.deepEqual(compareRange({ from: '2023-02-01', to: '2023-02-28' }, 'prev_year'), { from: '2022-02-01', to: '2022-02-28' });
  assert.deepEqual(compareRange({ from: '2026-05-04', to: '2026-05-10' }, 'prev_period'), { from: '2026-04-27', to: '2026-05-03' });
  assert.deepEqual(compareRange({ from: '2026-12-01', to: '2026-12-16' }, 'prev_period', undefined, 'this_month_to_date'), { from: '2026-11-01', to: '2026-11-16' });
  assert.deepEqual(compareRange(feb, 'ytd', APRIL), { from: '2025-04-01', to: '2026-02-28' });
});
