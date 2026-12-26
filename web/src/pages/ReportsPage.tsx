import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, ChevronsDownUp, ChevronsUpDown, RefreshCw } from 'lucide-react';
import {
  accountLedger,
  balanceSheetAsOf,
  listChartAccounts,
  profitLoss,
  trialBalanceAsOf,
  type DateRange,
} from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import type { SheetRow } from '../lib/exportSheet';
import { usePageTitle } from '../lib/pageTitle';
import { fmtUnits, toUnits } from '../lib/money';
import { todayStr } from '../lib/fiscalYear';
import { useCompany } from '../lib/useCompany';
import {
  PRESETS,
  addDays,
  compareRange,
  fiscalYearStart,
  presetRange,
  splitRange,
  type ColumnsBy,
  type Compare,
  type Preset,
  type Share,
} from '../lib/reportPeriods';
import StatementTable, {
  collapsibleIds,
  statementRows,
  withShares,
  useNodeLabel,
  type ColSpec,
} from '../components/StatementTable';
import CompareMenu from '../components/CompareMenu';
import AgingReport from '../components/AgingReport';
import ReportActions, { type ReportFile } from '../components/ReportActions';
import ReportsHome from './ReportsHome';
import { Checkbox, Combobox, DatePicker, IconButton, Select } from '../ui';
import type { AccountLedger, ChartAccount, Company, Statement } from '../lib/types';

type Tab = 'income' | 'balance' | 'trial' | 'detail';
const TABS: readonly Tab[] = ['income', 'balance', 'trial', 'detail'];
type AgingTab = 'ar_aging' | 'ap_aging';
const isAging = (v: string | null): v is AgingTab => v === 'ar_aging' || v === 'ap_aging';
const BYS: readonly ColumnsBy[] = ['total', 'month', 'quarter', 'year'];
const CMPS: readonly Compare[] = ['prev_year', 'prev_period', 'ytd', 'prev_ytd', 'custom'];
const SHARES: readonly Share[] = ['pct_row', 'pct_col', 'pct_expense', 'pct_income'];
// A balance sheet is as of a day: no year-to-date, no income or expenses.
const BS_CMPS: readonly Compare[] = ['prev_year', 'prev_period', 'custom'];
const BS_SHARES: readonly Share[] = ['pct_col'];
const MONTHS_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

const pick = <T extends string>(v: string | null, allowed: readonly T[], fallback: T): T =>
  allowed.includes(v as T) ? (v as T) : fallback;

/**
 * Reports: the reports home at /reports, or the report named by ?tab
 * (?account alone opens that account's ledger).
 */
export default function ReportsPage() {
  const { companyID = '' } = useParams();
  const { company, loaded } = useCompany(companyID);
  const [params] = useSearchParams();
  const tab = params.get('tab');
  if (!tab && !params.get('account')) {
    return <ReportsHome key={companyID} companyID={companyID} company={company} loaded={loaded} />;
  }
  if (isAging(tab)) {
    return (
      <div className="page">
        <main className="content report-page">
          <ReportTabs companyID={companyID} active={tab} />
          <AgingReport key={tab} companyID={companyID} company={company} kind={tab === 'ar_aging' ? 'ar' : 'ap'} />
        </main>
      </div>
    );
  }
  return <ReportView companyID={companyID} company={company} loaded={loaded} />;
}

/**
 * Back to the reports home, and the reports to switch between. Switching
 * keeps the period and other settings in the URL; a drill-down's Back goes.
 */
function ReportTabs({ companyID, active }: { companyID: string; active: Tab | AgingTab }) {
  const { t } = useLang();
  const [params, setParams] = useSearchParams();
  return (
    <div className="report-tabs no-print">
      <Link className="pill link report-home-link" to={`/c/${companyID}/reports`}>
        <ArrowLeft size={14} /> {t('report.allReports')}
      </Link>
      {[...TABS, 'ar_aging' as const, 'ap_aging' as const].map((id) => (
        <button
          key={id}
          className={`pill ${active === id ? 'active' : ''}`}
          onClick={() => {
            const next = new URLSearchParams(params);
            next.set('tab', id);
            next.delete('back');
            setParams(next, { replace: true });
          }}
        >
          {t(`report.title.${id}` as TKey)}
        </button>
      ))}
    </div>
  );
}

/**
 * One report, after QuickBooks Online's: a report period (presets or any
 * dates), columns by month / quarter / year, comparisons with other periods and
 * percentage columns, collapsible sections and sub-accounts, and a drill-down
 * from any account amount to its transactions. Everything lives in the URL
 * (?tab, period, from, to, by, cmp, zero, account), so a report can be
 * bookmarked, refreshed and reached back with the browser's Back.
 *
 *   Profit and Loss — income, cost of sales, gross profit, expenses, other
 *                     income and expenses, net income, over date ranges
 *   Balance Sheet   — current / non-current assets and liabilities, equity
 *                     with this year's net income, as of dates
 *   Trial Balance   — every account's debit or credit balance as of a date
 *   Account Ledger  — one account's transactions in the period
 */
function ReportView({ companyID, company, loaded }: { companyID: string; company?: Company; loaded: boolean }) {
  const { t, lang } = useLang();
  const navigate = useNavigate();
  const fyStart = company?.FiscalYearStart;
  const { label, totalLabel } = useNodeLabel();
  const [params, setParams] = useSearchParams();
  const today = todayStr();

  // ── Report settings from the URL ──
  const account = params.get('account') ?? '';
  const tab: Tab = pick(params.get('tab'), TABS, account ? 'detail' : 'income');
  const preset = pick<Preset>(params.get('period'), PRESETS, 'this_year_to_date');
  const presetR = presetRange(preset, today, fyStart);
  const from = preset === 'custom' ? params.get('from') || presetR.from : presetR.from;
  const to = preset === 'custom' ? params.get('to') || presetR.to : presetR.to;
  const by = tab === 'income' || tab === 'balance' ? pick(params.get('by'), BYS, 'total') : 'total';
  // ?cmp is a list of periods, the changes to show against each (<period>.amt,
  // <period>.pct) and percentages. Which of them apply depends on
  // the report and its columns; the others are kept for when they do.
  const cmp = params.get('cmp') ?? '';
  const chosen = cmp.split(',');
  const cmpFor = tab === 'income' ? CMPS : tab === 'balance' ? BS_CMPS : [];
  const shareFor = tab === 'income' ? SHARES : tab === 'balance' ? BS_SHARES : [];
  const periods = by === 'total' ? cmpFor.filter((c) => chosen.includes(c)) : [];
  const shares = shareFor.filter((s) => chosen.includes(s) && (s !== 'pct_row' || by !== 'total'));
  const lastYear = compareRange({ from, to }, 'prev_year');
  const custom: DateRange = { from: params.get('cfrom') || lastYear.from, to: params.get('cto') || lastYear.to };
  /** The dates a compared period covers. */
  const cmpRange = (c: Compare): DateRange => {
    if (c === 'custom') return custom;
    // A balance sheet's previous period ends the day before this one starts.
    if (c === 'prev_period' && tab === 'balance') return { from: '', to: addDays(from, -1) };
    return compareRange({ from, to }, c, fyStart, preset);
  };
  const zero = params.get('zero') === '1';
  const cameFromReport = params.get('back') === '1';

  /** Change URL settings; a null or empty value removes the parameter. */
  function patch(p: Record<string, string | null>, push = false) {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(p)) {
      if (v === null || v === '') next.delete(k);
      else next.set(k, v);
    }
    setParams(next, { replace: !push });
  }
  const setDates = (f: string, tt: string) => patch({ period: 'custom', from: f, to: tt });

  // ── Columns ──
  const colLabel = (r: DateRange): string => {
    if (by === 'month') {
      const [y, m] = r.from.split('-').map(Number);
      return lang === 'zh' ? `${y}年${m}月` : `${MONTHS_EN[m - 1]} ${y}`;
    }
    const ys = fiscalYearStart(r.from, fyStart);
    if (by === 'quarter') {
      const months = (Number(r.from.slice(0, 4)) - Number(ys.slice(0, 4))) * 12 + Number(r.from.slice(5, 7)) - Number(ys.slice(5, 7));
      return `FY${ys.slice(0, 4)} Q${Math.floor(months / 3) + 1}`;
    }
    return `FY${ys.slice(0, 4)}`;
  };
  const rangeText = (r: DateRange) => t('report.rangeText').replace('{from}', r.from).replace('{to}', r.to);

  /** What to ask the server for, and how to show its columns. */
  const plan = useMemo(() => {
    const base = splitRange({ from, to }, by, fyStart);
    const cols: ColSpec[] = [];
    /** An amount column, followed by the chosen percentages of it. */
    const value = (index: number, label: string, title?: string, rowTotal?: number) => {
      cols.push({ kind: 'value', index, label, title });
      for (const of of shares) {
        const col = { index, label: t(`report.cmp.${of}` as TKey), title: tab === 'balance' ? t('report.cmp.pct_colAssets') : t(`report.cmp.${of}Hint` as TKey) };
        if (of !== 'pct_row') cols.push({ kind: 'share', of, ...col });
        else if (rowTotal !== undefined && rowTotal !== index) cols.push({ kind: 'share', of, rowTotal, ...col });
      }
    };
    /** The compared periods' columns, and the chosen changes against each. */
    const compared = (first: number, name: (c: Compare, r: DateRange) => string) => periods.forEach((c, i) => {
      const r = cmpRange(c);
      value(first + i, name(c, r), rangeText(r));
      if (c === 'ytd') return; // not another period to measure a change from
      const of = periods.length > 1 ? ` · ${t(`report.cmp.of.${c}` as TKey)}` : '';
      if (chosen.includes(`${c}.amt`)) cols.push({ kind: 'change', cur: 0, prev: first + i, label: t('report.cmp.change') + of });
      if (chosen.includes(`${c}.pct`)) cols.push({ kind: 'pct', cur: 0, prev: first + i, label: t('report.cmp.pct') + of });
    });
    if (tab === 'income') {
      const ranges: DateRange[] = [...base];
      if (by !== 'total') {
        const total = base.length > 1 ? base.length : undefined;
        base.forEach((r, i) => value(i, colLabel(r), rangeText(r), total));
        if (total !== undefined) {
          ranges.push({ from, to });
          value(total, t('report.col.total'), rangeText({ from, to }));
        }
      } else {
        value(0, periods.length ? rangeText({ from, to }) : t('report.col.total'));
        ranges.push(...periods.map(cmpRange));
        compared(1, (c, r) => (c === 'custom' ? rangeText(r) : t(`report.cmp.${c}` as TKey)));
      }
      return { ranges, dates: [] as string[], cols };
    }
    if (tab === 'balance') {
      let dates = base.map((r) => r.to);
      if (by !== 'total') {
        dates.forEach((d, i) => value(i, d));
      } else {
        dates = [to, ...periods.map((c) => cmpRange(c).to)];
        value(0, periods.length ? to : t('report.col.total'));
        compared(1, (c, r) => (c === 'custom' ? r.to : `${t(`report.cmp.${c}` as TKey)} · ${r.to}`));
      }
      return { ranges: [] as DateRange[], dates, cols };
    }
    if (tab === 'trial') {
      cols.push(
        { kind: 'value', index: 0, label: t('ledger.debit') },
        { kind: 'value', index: 1, label: t('ledger.credit') },
      );
    }
    return { ranges: [] as DateRange[], dates: [to], cols };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, preset, from, to, by, cmp, custom.from, custom.to, fyStart, lang]);

  // ── Data ──
  /** The figures with what they are of; the page's settings may have moved on. */
  const [got, setGot] = useState<{ key: string; tab: Tab; plan: typeof plan; period: string; statement?: Statement; ledger?: AccountLedger } | null>(null);
  const [accounts, setAccounts] = useState<ChartAccount[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [tick, setTick] = useState(0);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());

  const valid = /^\d{4}-\d{2}-\d{2}$/.test(to) && (!periods.includes('custom') || tab === 'balance' || custom.from <= custom.to) && (!from || (/^\d{4}-\d{2}-\d{2}$/.test(from) && from <= to));

  const key = JSON.stringify([companyID, tab, from, to, plan.ranges, plan.dates, plan.cols, zero, tab === 'detail' && account]);
  // While the next figures load, the last ones of this report stay, dimmed and
  // under their own period; when that fails, or the dates make no sense, none.
  const live = valid && got?.tab === tab && (tab !== 'detail' || account) ? got : null;
  const statement = live?.statement ?? null;
  const ledger = live?.ledger ?? null;
  const shown = live?.plan ?? plan;
  /** The figures are the ones asked for: only then print or export them. */
  const fresh = !!live && live.key === key && !loading;
  const columns = useMemo(() => (statement ? withShares(shown.cols, statement.rows) : shown.cols), [shown, statement]);
  const wanted =
    tab === 'trial' || (tab === 'balance' && by === 'total')
      ? t('report.asOfText').replace('{d}', to)
      : rangeText({ from, to });
  const periodText = live?.period ?? wanted;

  useEffect(() => {
    if (!loaded || !valid) return;
    let alive = true;
    setError('');
    setLoading(true);
    const done = () => alive && setLoading(false);
    const fail = (e: unknown) => {
      if (!alive) return;
      setGot(null);
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    };
    if (tab === 'detail') {
      if (!account) {
        setGot(null);
        done();
      } else {
        accountLedger(companyID, account, from, to)
          .then((l) => alive && setGot({ key, tab, plan, period: wanted, ledger: l }))
          .catch(fail)
          .finally(done);
      }
    } else {
      const req =
        tab === 'income'
          ? profitLoss(companyID, plan.ranges, zero)
          : tab === 'balance'
            ? balanceSheetAsOf(companyID, plan.dates, zero)
            : trialBalanceAsOf(companyID, to, zero);
      req
        .then((s) => alive && setGot({ key, tab, plan, period: wanted, statement: s }))
        .catch(fail)
        .finally(done);
    }
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, loaded, valid, tab, plan, zero, account, tick]);

  // The account picker of the ledger.
  useEffect(() => {
    if (tab !== 'detail' || accounts.length) return;
    listChartAccounts(companyID)
      .then((a) => setAccounts(a ?? []))
      .catch((e) => setError(e instanceof Error ? e.message : t('common.loadFailed')));
  }, [companyID, tab, accounts.length]);

  /** Open an account's transactions for a column (browser Back returns). */
  function drill(code: string, index: number) {
    let r: DateRange;
    if (tab === 'income') r = shown.ranges[index];
    else {
      const d = shown.dates[Math.min(index, shown.dates.length - 1)];
      r = { from: fiscalYearStart(d, fyStart), to: d };
    }
    patch({ tab: 'detail', account: code, period: 'custom', from: r.from, to: r.to, back: '1', by: null, cmp: null }, true);
  }

  // ── Header and export ──
  const titleKey = `report.title.${tab}` as TKey;

  usePageTitle(tab === 'detail' && ledger ? `${t(titleKey)} ${ledger.Account.Code}` : t(titleKey), company?.Name);

  /** The report for printing and export; all: also what is collapsed on screen. */
  function build(all: boolean): ReportFile | null {
    const name = company?.Name ?? 'Citus';
    if (tab === 'detail' && ledger) {
      const { pl, foreign } = ledgerShape(ledger, company?.BaseCurrency ?? '');
      const money = (v: string) => ({ money: toUnits(v) });
      const some = (v: string) => (toUnits(v) ? money(v) : '');
      const gap = foreign ? [''] : [];
      const rows: SheetRow[] = ledger.Lines.map((l) => ({
        cells: [{ date: l.EntryDate }, entryNo({ fiscal_year: l.FiscalYear, entry_no: l.EntryNo }), t(`report.entryType.${l.EntryType}` as TKey), lineMemo(l),
          ...(foreign ? [foreignText(l, company?.BaseCurrency ?? '')] : []), some(l.BaseDebit), some(l.BaseCredit), money(l.Balance)],
      }));
      if (!pl) rows.unshift({ bold: true, cells: [t('report.ledger.opening'), '', '', '', ...gap, '', '', money(ledger.Opening)] });
      rows.push({ bold: true, total: true, cells: [t('report.ledger.closing'), '', '', '', ...gap, money(ledger.Debit), money(ledger.Credit), money(ledger.Closing)] });
      return { name: `${name}-${ledger.Account.Code}-${from}-${to}`, sheet: {
        heading: [name, `${t(titleKey)} · ${ledger.Account.Code} ${ledger.Account.Name}`, periodText],
        columns: [t('doc.date'), t('report.ledger.entry'), t('report.ledger.type'), t('report.ledger.memo'),
          ...(foreign ? [t('report.ledger.foreign')] : []), t('ledger.debit'), t('ledger.credit'), t('chart.balance')],
        rows,
      } };
    }
    if (!statement) return null;
    return { name: `${name}-${t(titleKey)}-${to}`, sheet: {
      heading: [name, t(titleKey), periodText],
      columns: ['', ...columns.map((c) => c.label)],
      rows: statementRows(statement.rows, columns, label, totalLabel, all ? undefined : collapsed),
    } };
  }

  const allIds = useMemo(() => (statement ? collapsibleIds(statement.rows) : []), [statement]);
  const toggle = (id: string) =>
    setCollapsed((s) => {
      const n = new Set(s);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });

  const diff = statement?.difference?.find((d) => toUnits(d) !== 0n);

  return (
    <div className="page">
      <main className="content report-page">
        <ReportTabs companyID={companyID} active={tab} />

        <section className="card report-filters no-print">
          {tab === 'detail' && (
            <label className="report-filter report-filter-account">
              <span>{t('ledger.account')}</span>
              <Combobox
                value={account}
                onChange={(v) => patch({ account: v })}
                options={accounts.map((a) => ({ value: a.code, label: `${a.code} ${a.name}`, keywords: a.name }))}
                placeholder={t('report.ledger.pick')}
                ariaLabel={t('report.ledger.pick')}
              />
            </label>
          )}
          <label className="report-filter">
            <span>{t('report.periodLabel')}</span>
            <Select
              value={preset}
              onChange={(v) => patch(v === 'custom' ? { period: v, from, to } : { period: v, from: null, to: null })}
              options={PRESETS.map((p) => ({ value: p, label: t(`report.preset.${p}` as TKey) }))}
              ariaLabel={t('report.periodLabel')}
            />
          </label>
          {tab !== 'trial' && (
            <label className="report-filter report-filter-date">
              <span>{t('report.from')}</span>
              <DatePicker value={from} onChange={(v) => setDates(v, to)} ariaLabel={t('report.from')} />
            </label>
          )}
          <label className="report-filter report-filter-date">
            <span>{tab === 'trial' ? t('report.asOf') : t('report.to')}</span>
            <DatePicker value={to} onChange={(v) => setDates(from, v)} ariaLabel={t('report.to')} />
          </label>
          {(tab === 'income' || tab === 'balance') && (
            <>
              <label className="report-filter">
                <span>{t('report.columnsBy')}</span>
                <Select
                  value={by}
                  onChange={(v) => patch({ by: v === 'total' ? null : v })}
                  options={BYS.map((b) => ({ value: b, label: t(`report.by.${b}` as TKey) }))}
                  ariaLabel={t('report.columnsBy')}
                />
              </label>
              <div className="report-filter">
                <span>{t('report.compare')}</span>
                <CompareMenu
                  value={chosen}
                  onChange={(v) => patch({ cmp: v.join(',') })}
                  groups={[
                    { title: t('report.cmp.periods'), options: cmpFor.map((c) => ({
                      id: c, label: t(`report.cmp.${c}` as TKey), disabled: by !== 'total',
                      hint: by !== 'total' ? t('report.cmpOnlyTotal') : tab === 'balance' ? cmpRange(c).to : rangeText(cmpRange(c)),
                      // Year-to-date isn't another period to measure a change from.
                      extras: c === 'ytd' ? undefined : [
                        { id: `${c}.amt`, label: t('report.cmp.change') },
                        { id: `${c}.pct`, label: t('report.cmp.pct') },
                      ],
                    })) },
                    { title: t('report.cmp.shares'), options: shareFor.map((s) => ({
                      id: s, label: t(`report.cmp.${s}` as TKey), disabled: s === 'pct_row' && by === 'total',
                      hint: tab === 'balance' ? t('report.cmp.pct_colAssets') : t(`report.cmp.${s}Hint` as TKey),
                    })) },
                  ]}
                />
              </div>
              {periods.includes('custom') && (
                <>
                  {tab === 'income' && (
                    <label className="report-filter report-filter-date">
                      <span>{t('report.cmp.from')}</span>
                      <DatePicker value={custom.from} onChange={(v) => patch({ cfrom: v })} ariaLabel={t('report.cmp.from')} />
                    </label>
                  )}
                  <label className="report-filter report-filter-date">
                    <span>{t('report.cmp.to')}</span>
                    <DatePicker value={custom.to} onChange={(v) => patch({ cto: v })} ariaLabel={t('report.cmp.to')} />
                  </label>
                </>
              )}
            </>
          )}
          {tab !== 'detail' && (
            <div className="report-filter report-filter-check">
              <Checkbox checked={zero} onChange={(v) => patch({ zero: v ? '1' : null })} label={t('report.showZero')} />
            </div>
          )}
        </section>

        {(!valid || error) && <div className="error no-print" role="alert">{valid ? error : t('report.badDates')}</div>}

        <section className="card report-sheet">
          <div className="stmt-toolbar no-print">
            {tab === 'detail' && cameFromReport && (
              <button className="ghost" onClick={() => navigate(-1)}>
                <ArrowLeft size={14} /> {t('common.back')}
              </button>
            )}
            <div className="grow" />
            {tab !== 'detail' && allIds.length > 0 && (
              <>
                <IconButton icon={ChevronsUpDown} label={t('report.expandAll')} onClick={() => setCollapsed(new Set())} />
                <IconButton icon={ChevronsDownUp} label={t('report.collapseAll')} onClick={() => setCollapsed(new Set(allIds))} />
              </>
            )}
            <IconButton icon={RefreshCw} label={t('report.refresh')} loading={loading} onClick={() => setTick((n) => n + 1)} />
            <ReportActions disabled={!fresh} build={build} />
          </div>

          <header className="stmt-header">
            <div className="stmt-company">{company?.Name}</div>
            <div className="stmt-title">
              {t(titleKey)}
              {tab === 'detail' && ledger && ` · ${ledger.Account.Code} ${ledger.Account.Name}`}
            </div>
            <div className="stmt-period">{periodText}</div>
          </header>

          {loading && !statement && !ledger && <p className="muted">{t('common.loading')}</p>}

          {tab !== 'detail' && statement && (
            <>
              <div className="stmt-scroll">
              <table className={`stmt stmt-figures${loading ? ' stale' : ''}`}>
                <thead>
                  <tr>
                    <th />
                    {columns.map((c, i) => (
                      <th key={i} className="num" title={'title' in c ? c.title : undefined}>{c.label}</th>
                    ))}
                  </tr>
                </thead>
                <StatementTable rows={statement.rows} columns={columns} collapsed={collapsed} onToggle={toggle} onDrill={drill} />
              </table>
              </div>
              {tab === 'trial' && (
                diff === undefined
                  ? <p className="report-check ok">✓ {t('report.balanced')}</p>
                  : <p className="report-check bad">⚠ {t('report.unbalanced')} {fmtUnits(toUnits(diff))}</p>
              )}
              {tab === 'balance' && diff !== undefined && (
                <p className="report-check bad">⚠ {t('report.bsUnbalanced')} {fmtUnits(toUnits(diff))}</p>
              )}
              <p className="muted small no-print">{t('report.drillHint')}</p>
            </>
          )}

          {tab === 'detail' && !account && <p className="muted">{t('report.ledger.pick')}</p>}
          {tab === 'detail' && ledger && <LedgerTable companyID={companyID} ledger={ledger} base={company?.BaseCurrency ?? ''} />}
        </section>
      </main>
    </div>
  );
}

type LedgerLine = AccountLedger['Lines'][number];

/** Whether a ledger is of an income or expense account, and has foreign lines. */
const ledgerShape = (ledger: AccountLedger, base: string) => ({
  pl: ledger.Account.Type === 'income' || ledger.Account.Type === 'expense',
  foreign: ledger.Lines.some((l) => l.Currency !== base),
});
const lineMemo = (l: LedgerLine) => l.Memo || (l.SourceModule ? `${l.SourceModule} ${l.SourceID}` : '');
const foreignText = (l: LedgerLine, base: string) =>
  l.Currency !== base ? `${l.Currency} ${fmtUnits(toUnits(toUnits(l.Debit) > 0n ? l.Debit : `-${l.Credit}`))}` : '';

/** An account's transactions with opening, running and ending balances. */
function LedgerTable({ companyID, ledger, base }: { companyID: string; ledger: AccountLedger; base: string }) {
  const { t } = useLang();
  const fmt = (v: string) => fmtUnits(toUnits(v));
  const { pl, foreign } = ledgerShape(ledger, base);
  const cols = foreign ? 8 : 7;
  return (
    <>
      <p className="muted small no-print">{t(pl ? 'report.ledger.plHint' : 'report.ledger.bsHint')}</p>
      <table className="stmt stmt-ledger">
        <thead>
          <tr>
            <th>{t('doc.date')}</th>
            <th>{t('report.ledger.entry')}</th>
            <th>{t('report.ledger.type')}</th>
            <th>{t('report.ledger.memo')}</th>
            {foreign && <th className="num">{t('report.ledger.foreign')}</th>}
            <th className="num">{t('ledger.debit')}</th>
            <th className="num">{t('ledger.credit')}</th>
            <th className="num">{t('chart.balance')}</th>
          </tr>
        </thead>
        <tbody>
          {!pl && (
            <tr className="stmt-computed">
              <td colSpan={cols - 1}>{t('report.ledger.opening')}</td>
              <td className="num">{fmt(ledger.Opening)}</td>
            </tr>
          )}
          {ledger.Lines.length === 0 && (
            <tr><td colSpan={cols} className="muted">{t('report.ledger.empty')}</td></tr>
          )}
          {ledger.Lines.map((l, i) => (
            <tr key={`${l.EntryID}-${i}`}>
              <td className="nowrap">{l.EntryDate}</td>
              <td className="nowrap"><Link to={`/c/${companyID}/entries/${l.EntryID}`}>{entryNo({ fiscal_year: l.FiscalYear, entry_no: l.EntryNo })}</Link></td>
              <td>{t(`report.entryType.${l.EntryType}` as TKey)}</td>
              <td>{lineMemo(l)}</td>
              {foreign && (
                <td className="num nowrap">{foreignText(l, base)}</td>
              )}
              <td className="num">{toUnits(l.BaseDebit) ? fmt(l.BaseDebit) : ''}</td>
              <td className="num">{toUnits(l.BaseCredit) ? fmt(l.BaseCredit) : ''}</td>
              <td className="num">{fmt(l.Balance)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="stmt-summary">
            <td colSpan={foreign ? 5 : 4}>{t('report.ledger.closing')}</td>
            <td className="num">{fmt(ledger.Debit)}</td>
            <td className="num">{fmt(ledger.Credit)}</td>
            <td className="num">{fmt(ledger.Closing)}</td>
          </tr>
        </tfoot>
      </table>
    </>
  );
}
