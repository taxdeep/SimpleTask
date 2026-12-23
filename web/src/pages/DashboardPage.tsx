import { useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { balanceSheet, incomeStatement, myCompanies, trialBalance } from '../lib/api';
import { currentFiscalYear, todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import type { BalanceRow } from '../lib/types';
import { useCompanyCurrencies } from '../lib/currencies';

/**
 * The company home page. Mirrors the reference layout:
 *   top   — greeting + quick actions + "Business at a glance" cards
 *   bottom — the trial balance / report table
 *
 * Amounts stay strings; we only sum locally for display, never reformat them.
 * The fiscal year is derived from the company's fiscal_year_start, not hard-coded.
 */
export default function DashboardPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [tb, setTb] = useState<BalanceRow[]>([]);
  const [income, setIncome] = useState<BalanceRow[]>([]);
  const [sheet, setSheet] = useState<BalanceRow[]>([]);
  const [year, setYear] = useState(new Date().getFullYear());
  const [asOf, setAsOf] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  async function load() {
    setLoading(true);
    setError('');
    try {
      // Resolve the company to read its fiscal_year_start, then use the
      // current accounting year for every report.
      const current = (await myCompanies()).companies?.find((c) => c.ID === companyID);
      const fy = currentFiscalYear(current);
      setYear(fy);
      // Use the local date, not toISOString(): the latter is UTC and would
      // report "yesterday" for any local time before the UTC offset (e.g.
      // 2026-12-16 20:00 in UTC-7 → "2026-12-17" or the reverse).
      setAsOf(todayStr());

      const [a, b, c] = await Promise.all([
        trialBalance(companyID, fy),
        incomeStatement(companyID, fy),
        balanceSheet(companyID, fy),
      ]);
      setTb(a);
      setIncome(b);
      setSheet(c);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // Net profit = income − expense, straight from the income statement rows.
  const totals = useMemo(() => {
    let inc = 0;
    let exp = 0;
    for (const r of income) {
      const d = parseFloat(r.Debit || '0');
      const c = parseFloat(r.Credit || '0');
      if (r.AccountType === 'income') inc += c - d;
      if (r.AccountType === 'expense') exp += d - c;
    }
    return { income: inc, expense: exp, net: inc - exp };
  }, [income]);

  const cash = useMemo(() => {
    const r = sheet.find((x) => x.AccountCode === '1000');
    if (!r) return '0.00';
    return (parseFloat(r.Debit || '0') - parseFloat(r.Credit || '0')).toFixed(2);
  }, [sheet]);

  const fmt = (n: number) =>
    (n < 0 ? '-' : '') +
    Math.abs(n).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });

  const cur = useCompanyCurrencies(companyID).base;
  // Greeting by the local time of day.
  const hour = new Date().getHours();
  const greet = hour < 12 ? 'dash.morning' : hour < 18 ? 'dash.afternoon' : 'dash.evening';
  const base = `/c/${companyID}`;

  return (
    <div className="dash">
      {/* ── Top: greeting + quick actions + at-a-glance ─────────────────── */}
      <section className="dash-top">
        <h1 className="dash-greeting">{t('dash.greeting')}{t(greet)}</h1>

        <div className="dash-actions">
          <Link to={`${base}/ar/invoices/new?new=invoice`} className="pill">{t('dash.actions.invoice')} +</Link>
          <Link to={`${base}/ap/bills/new?new=bill`} className="pill">{t('dash.actions.bill')} +</Link>
          <Link to={`${base}/entries/new`} className="pill">{t('dash.actions.entry')} +</Link>
        </div>

        <h2 className="dash-section-title">{t('dash.glance.title')}</h2>

        <div className="dash-cards">
          <article className="card dash-card">
            <header><strong>{t('dash.pnl.title')}</strong><span className="muted">{year}</span></header>
            <p className="dash-card-net">{t('dash.pnl.net')}</p>
            <p className="dash-card-amount">{fmt(totals.net)} {cur}</p>
            <ul className="dash-bars">
              <li>
                <span>{t('dash.pnl.income')} <b>{fmt(totals.income)}</b></span>
                <div className="bar"><i style={{ width: barWidth(totals.income, totals.income, totals.expense) }} /></div>
              </li>
              <li>
                <span>{t('dash.pnl.expense')} <b>{fmt(totals.expense)}</b></span>
                <div className="bar warn"><i style={{ width: barWidth(totals.expense, totals.income, totals.expense) }} /></div>
              </li>
            </ul>
          </article>

          <article className="card dash-card">
            <header><strong>{t('dash.exp.title')}</strong><span className="muted">{t('dash.exp.period')}</span></header>
            <p className="dash-card-amount">{fmt(totals.expense)} {cur}</p>
            <ul className="dash-list">
              {expenseTop(totals.expense, income, t('dash.exp.spent')).map(([name, amt]) => (
                <li key={name}><span className="dot" /> {name} <b>{fmt(amt)}</b></li>
              ))}
            </ul>
          </article>

          <article className="card dash-card">
            <header><strong>{t('dash.bank.title')}</strong><span className="muted">{asOf || todayStr()}</span></header>
            <ul className="dash-list bank">
              <li>
                <div>
                  <p>{t('dash.cashAccount')}</p>
                  <p className="muted">{t('dash.bank.balance')}</p>
                </div>
                <b>{fmt(parseFloat(cash))} {cur}</b>
              </li>
            </ul>
            <Link to={`${base}/entries`} className="dash-card-link">{t('dash.bank.all')} »</Link>
          </article>
        </div>
      </section>

      {/* ── Bottom: reports table ──────────────────────────────────────── */}
      <section className="dash-bottom">
        <article className="card list-card">
          <header className="list-head">
            <h2>{t('dash.report.title')} · {t('ledger.trial')}</h2>
            <span className="muted">{year} · {tb.length}</span>
          </header>
          {loading && <p className="muted">{t('common.loading')}</p>}
          {error && <div className="error">{error}</div>}
          {!loading && (
            <table className="report">
              <thead>
                <tr><th>{t('ledger.account')}</th><th>{t('doc.name')}</th><th className="num">{t('ledger.debit')}</th><th className="num">{t('ledger.credit')}</th></tr>
              </thead>
              <tbody>
                {tb.map((r) => (
                  <tr key={r.AccountCode || `computed:${r.Computed}`}>
                    <td>{r.AccountCode}</td>
                    <td>{r.Computed ? t(`report.computed.${r.Computed}`) : r.AccountName}</td>
                    <td className="num">{r.Debit}</td>
                    <td className="num">{r.Credit}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </article>
      </section>
    </div>
  );
}

function barWidth(v: number, inc: number, exp: number) {
  const max = Math.max(Math.abs(inc), Math.abs(exp), 1);
  return `${Math.max(4, (Math.abs(v) / max) * 100)}%`;
}

/** Largest expense lines, for the "spending" card. */
function expenseTop(
  expenseTotal: number,
  rows: BalanceRow[],
  fallbackLabel: string,
): [string, number][] {
  const list = rows
    .filter((r) => r.AccountType === 'expense')
    .map((r) => [r.AccountName, parseFloat(r.Debit || '0') - parseFloat(r.Credit || '0')] as [string, number])
    .sort((a, b) => b[1] - a[1]);
  if (list.length === 0) return [[fallbackLabel, expenseTotal]];
  return list.slice(0, 3);
}
