import assert from 'node:assert/strict';
import { test } from 'node:test';
import { centsText, evalAmount, roundCents, toCents } from '../src/lib/calc.ts';
import { fmtUnits, toUnits } from '../src/lib/money.ts';
import { chequeNumbers, datesBetween, isBad, isEmployee, nextEmployeeNo, nextPeriod, vacationRateLow } from '../src/lib/payroll.ts';

test('sums typed in an amount field', () => {
  assert.equal(evalAmount('40*18.5'), 740);
  assert.equal(evalAmount('(8+7.5)*2'), 31);
  assert.equal(evalAmount('abc'), null);
  assert.equal(evalAmount('1/0'), null);
  assert.equal(centsText(toCents('19.99')), '19.99');
  assert.equal(roundCents(1.005 * 100), 101);
  assert.equal(isBad('-1'), true);
  assert.equal(isBad('8+4'), false);
  assert.equal(isBad(''), false);
});

test('money is rounded half away from zero and never through a float', () => {
  assert.equal(fmtUnits(toUnits('1234567.885')), '1,234,567.89');
  assert.equal(fmtUnits(toUnits('-0.005')), '-0.01');
  assert.equal(fmtUnits(toUnits('-0.004')), '0.00');
  assert.equal(fmtUnits(toUnits('90071992547409.93')), '90,071,992,547,409.93');
});

test('cheque numbers keep their zeros', () => {
  assert.deepEqual(chequeNumbers('0099', 3), ['0099', '0100', '0101']);
  assert.deepEqual(chequeNumbers('999', 2), ['999', '1000']);
  assert.deepEqual(chequeNumbers('A12', 2), []);
});

test('the next pay period', () => {
  const run = (pay_frequency: number, period_end: string, pay_date: string, more = {}) => ({ pay_frequency, period_end, pay_date, run_type: 'regular', status: 'finalized', ...more }) as never;
  assert.deepEqual(nextPeriod([run(24, '2026-02-15', '2026-02-20')], 24), { start: '2026-02-16', end: '2026-02-28', pay: '2026-03-05' });
  assert.deepEqual(nextPeriod([run(26, '2026-12-20', '2026-12-25')], 26), { start: '2026-12-21', end: '2027-01-03', pay: '2027-01-08' });
  assert.deepEqual(nextPeriod([run(12, '2026-01-31', '2026-01-31')], 12), { start: '2026-02-01', end: '2026-02-28', pay: '2026-02-28' });
  assert.equal(nextPeriod([run(52, '2026-01-31', '2026-01-31', { status: 'void' })], 52), null);
  assert.equal(datesBetween('2026-02-27', '2026-03-02').length, 4);
});

test('who a pasted line belongs to', () => {
  const ann = { employee_no: '007', employee_name: 'Lee, Ann' };
  for (const text of ['7', '007', 'ann lee', 'Lee,Ann']) assert.equal(isEmployee(text, ann), true, text);
  for (const text of ['', '70', 'Ann']) assert.equal(isEmployee(text, ann), false, text);
  assert.equal(nextEmployeeNo(['001', '002', 'E-7']), '003');
  assert.equal(nextEmployeeNo([]), '001');
});

test('vacation pay below the BC minimum', () => {
  const e = { province: 'BC', hire_date: '2021-12-26', vacation_method: 'accrue', vacation_rate: '4', status: 'active' } as never;
  assert.equal(vacationRateLow(e, '2026-12-25'), false);
  assert.equal(vacationRateLow(e, '2026-12-26'), true);
});
