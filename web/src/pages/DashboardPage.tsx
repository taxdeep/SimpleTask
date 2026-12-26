import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { balanceSheetAsOf, profitLoss, trialBalanceAsOf } from '../lib/api';
import { useNodeLabel } from '../components/StatementTable';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { presetRange } from '../lib/reportPeriods';
import { amountOf, nodeOf } from '../lib/statement';
import type { Statement } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { useRefreshOnFocus } from '../lib/refresh';
import { useLatest } from '../lib/latest';
import { Button } from '../ui';

/** One report of the page: nothing yet, its figures, or why there are none. */
type Load = { s?: Statement; error?: string };

/**
 * The company home page. Mirrors the reference layout:
 *   top   — greeting + quick actions + "Business at a glance" cards
 *   bottom — the trial balance / report table
 *
 * The figures are those of the reports as of today (the same requests as the
 * reports home), so the two always agree. A figure that is not there yet
 * shows as "…" and one that failed as "—", never as 0.00.
 */
export default function DashboardPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company, loaded } = useCompany(companyID);
  const { label } = useNodeLabel();
  const [pl, setPl] = useState<Load>({});
  const [bs, setBs] = useState<Load>({});
  const [tb, setTb] = useState<Load>({});
  const [tick, setTick] = useState(0);
  const today = todayStr();
  const ytd = presetRange('this_year_to_date', today, company?.FiscalYearStart);

  const latest = useLatest();
  /** quiet: what is there stays when it cannot be read again. */
  function read(quiet = false) {
    const live = latest();
    const into = (req: Promise<Statement>, set: (l: Load) => void) => req
      .then((s) => live() && set({ s }))
      .catch((e) => live() && !quiet && set({ error: e instanceof Error ? e.message : t('common.loadFailed') }));
    into(profitLoss(companyID, [ytd], false), setPl);
    into(balanceSheetAsOf(companyID, [today], false), setBs);
    into(trialBalanceAsOf(companyID, today, false), setTb);
    return () => { latest(); };
  }
  useEffect(() => {
    setPl({});
    setBs({});
    setTb({});
    if (loaded) return read();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, loaded, tick]);
  useRefreshOnFocus(() => { if (loaded) read(true); });

  const cur = company?.BaseCurrency ?? '';
  const error = pl.error || bs.error || tb.error || '';
  const figure = (l: Load, of: (s: Statement) => bigint, unit = '') => (l.s ? `${fmtUnits(of(l.s))}${unit && ` ${unit}`}` : l.error ? '—' : '…');
  const net = (s: Statement) => amountOf(s.rows, 'net_income');
  const income = (s: Statement) => amountOf(s.rows, 'income') + amountOf(s.rows, 'other_income');
  // Cost of sales included, so that income less this is the net profit.
  const expense = (s: Statement) => income(s) - net(s);
  const width = (of: (s: Statement) => bigint) => (pl.s ? barWidth(Number(of(pl.s)), Number(income(pl.s)), Number(expense(pl.s))) : 0);
  /** The largest expense accounts, a parent with its sub-accounts. */
  const top = !pl.s ? [] : ['cogs', 'expense', 'other_expense'].flatMap((k) => nodeOf(pl.s!.rows, k)?.children ?? [])
    .map((n) => ({ code: n.code ?? '', name: n.name ?? '', amount: toUnits((n.total ?? n.amounts ?? [])[0]) }))
    .sort((a, b) => (a.amount < b.amount ? 1 : a.amount > b.amount ? -1 : 0)).slice(0, 3);
  const side = (v?: string) => (toUnits(v) === 0n ? '' : fmtUnits(toUnits(v)));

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
        {error && (
          <div className="error dash-error" role="alert">
            {error} <Button size="sm" variant="secondary" onClick={() => setTick((n) => n + 1)}>{t('ui.action.retry')}</Button>
          </div>
        )}

        <div className="dash-cards">
          <article className="card dash-card">
            <header><strong>{t('dash.pnl.title')}</strong><span className="muted">{t('report.preset.this_year_to_date')}</span></header>
            <p className="dash-card-net">{t('dash.pnl.net')}</p>
            <p className="dash-card-amount">{figure(pl, net, cur)}</p>
            <ul className="dash-bars">
              <li>
                <span>{t('dash.pnl.income')} <b>{figure(pl, income)}</b></span>
                <div className="bar"><i style={{ width: width(income) }} /></div>
              </li>
              <li>
                <span>{t('dash.pnl.expense')} <b>{figure(pl, expense)}</b></span>
                <div className="bar warn"><i style={{ width: width(expense) }} /></div>
              </li>
            </ul>
          </article>

          <article className="card dash-card">
            <header><strong>{t('dash.exp.title')}</strong><span className="muted">{t('report.preset.this_year_to_date')}</span></header>
            <p className="dash-card-amount">{figure(pl, expense, cur)}</p>
            <ul className="dash-list">
              {top.map((x) => (
                <li key={x.code}><span className="dot" /> {x.name} <b>{fmtUnits(x.amount)}</b></li>
              ))}
            </ul>
          </article>

          <article className="card dash-card">
            <header><strong>{t('dash.bank.title')}</strong><span className="muted">{today}</span></header>
            <ul className="dash-list bank">
              <li>
                <div>
                  <p><Link to={`${base}/reports?tab=balance`}>{t('rpt.home.kpi.cash')}</Link></p>
                  <p className="muted">{t('dash.bank.balance')}</p>
                </div>
                <b>{figure(bs, (s) => amountOf(s.rows, 'cash'), cur)}</b>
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
            <span className="muted">{t('report.asOfText').replace('{d}', today)}</span>
          </header>
          {!tb.s && <p className="muted">{tb.error ? '—' : t('common.loading')}</p>}
          {tb.s && (
            <table className="report">
              <thead>
                <tr><th>{t('ledger.account')}</th><th>{t('doc.name')}</th><th className="num">{t('ledger.debit')}</th><th className="num">{t('ledger.credit')}</th></tr>
              </thead>
              <tbody>
                {tb.s.rows.map((r) => (
                  <tr key={r.code || r.key} className={r.kind === 'summary' ? 'report-total' : undefined}>
                    <td>{r.code}</td>
                    <td>{r.kind === 'account' ? r.name : label(r)}</td>
                    <td className="num">{side(r.amounts?.[0])}</td>
                    <td className="num">{side(r.amounts?.[1])}</td>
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
