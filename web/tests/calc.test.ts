// Run: npm test (Node 24 reads TypeScript itself; no test library needed).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { decimals, isNumber, parseMoney } from '../src/lib/calc.ts';
import { plainUnits } from '../src/lib/money.ts';

test('parseMoney reads what is certainly an amount', () => {
  for (const [text, want] of [
    ['100', '100.00'], ['1,250.50', '1250.50'], [' $1,234.00 ', '1234.00'], ['1 234.50', '1234.50'], ['1\u00a0234.50', '1234.50'],
    ['(500)', '-500.00'], ['($1,234.56)', '-1234.56'], ['-$50', '-50.00'], ['$-50', '-50.00'], ['−50', '-50.00'],
    ['1200/12', '100.00'], ['=(50+25)*2', '150.00'], ['(50+50)', '100.00'], ['1,000+1', '1001.00'], ['100/3', '33.33'], ['-(5+5)', '-10.00'],
    ['0', '0.00'], ['.5', '0.50'], ['5.', '5.00'], ['12.3400', '12.34'], ['9999999999999.99', '9999999999999.99'],
  ]) {
    const u = parseMoney(text);
    assert.notEqual(u, null, text);
    assert.equal(plainUnits(u!), want, text);
  }
});

test('parseMoney refuses the rest instead of guessing', () => {
  for (const text of ['', '  ', '12abc', 'abc', '1,5', '1,23', '12,34.00', '12.5.0', '10 20', '1.005', '5+', '(5', '1/0', '--', '.', '1e5', '99999999999999999']) {
    assert.equal(parseMoney(text), null, JSON.stringify(text));
  }
});

test('quantities and prices', () => {
  for (const s of ['1', '-1', '1,000.5', '.5', '1.23456']) assert.ok(isNumber(s), s);
  for (const s of ['', '-', '1,5', '1/2', '$1', '1 000']) assert.ok(!isNumber(s), s);
  assert.deepEqual(['1', '1.', '1.2300', '1.23456', '1.230001'].map(decimals), [0, 0, 2, 5, 6]);
});
