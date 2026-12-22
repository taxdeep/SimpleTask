import { Fragment, useEffect, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { balanceSheet, incomeStatement, trialBalance, accountDetail } from '../lib/api';
import { useFiscalYear } from '../lib/useFiscalYear';
import { useUrlTab } from '../lib/urlTab';
import { useLang } from '../lib/i18n';
import { fmtUnits, netUnits, sumUnits, toUnits } from '../lib/money';
import type { AccountDetail, BalanceRow } from '../lib/types';

type Tab = 'trial' | 'balance' | 'income' | 'detail';
const TABS: readonly Tab[] = ['trial', 'balance', 'income', 'detail'];
type AccountType = BalanceRow['AccountType'];

/** Stable React key: computed rows have no account code. */
const rowKey = (r: BalanceRow) => r.AccountCode || `computed:${r.Computed ?? r.AccountName}`;

/** Credit-natural types (liability, equity, income) are shown credit-positive. */
const creditNatural = (t: AccountType) => t === 'liability' || t === 'equity' || t === 'income';
/** A row's amount on its natural side, in 1/10000 units. */
const natural = (r: BalanceRow) => (creditNatural(r.AccountType) ? -netUnits(r) : netUnits(r));

/**
 * Reports page. Tabs:
 *   Trial balance    — income/expense: the year's activity before closing;
 *                      balance-sheet accounts: cumulative balances
 *   Balance sheet    — cumulative to the end of the fiscal year, with income
 *                      not yet closed into equity shown as a computed row
 *   Income statement — the fiscal year's income and expenses, unaffected by
 *                      month-end / year-end closing entries
 *   Account detail   — one account's activity and balance per fiscal period
 *
 * Amounts stay strings (ADR D2); totals are summed exactly (lib/money).
 */
export default function ReportsPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { year, today } = useFiscalYear(companyID);
  // The tab lives in the URL (?tab=); ?account=<code> (also from the global
  // search) is the account shown under Account detail.
  const [params] = useSearchParams();
  const wantedAccount = params.get('account') ?? '';
  const [tab, setTab] = useUrlTab<Tab>(TABS, wantedAccount ? 'detail' : 'trial');
  const [tb, setTb] = useState<BalanceRow[]>([]);
  const [sheet, setSheet] = useState<BalanceRow[]>([]);
  const [income, setIncome] = useState<BalanceRow[]>([]);
  const [detail, setDetail] = useState<AccountDetail | null>(null);
  const [detailCode, setDetailCode] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const asOf = today;

  async function load() {
    setLoading(true);
    setError('');
    try {
      const [a, b, c] = await Promise.all([
        trialBalance(companyID, year),
        balanceSheet(companyID, year),
        incomeStatement(companyID, year),
      ]);
      setTb(a ?? []);
      setSheet(b ?? []);
      setIncome(c ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    } finally {
      setLoading(false);
    }
  }

  /** Open an account's detail: the URL changes and the effect below loads it. */
  function loadDetail(code: string) {
    setTab('detail', { account: code });
  }

  async function fetchDetail(code: string) {
    setError('');
    setDetailCode(code);
    setDetail(null);
    try {
      setDetail(await accountDetail(companyID, code));
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  // Load the account detail when its tab is open (also after a refresh).
  useEffect(() => {
    if (tab === 'detail' && wantedAccount && wantedAccount !== detailCode) fetchDetail(wantedAccount);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, wantedAccount, tab]);

  const fmt = (v: string) => fmtUnits(toUnits(v));

  /** Account code cell: a drill-down link, or a dash for a computed row. */
  const codeCell = (r: BalanceRow) =>
    r.Computed ? (
      <span className="muted" title={t('report.computedHint')}>—</span>
    ) : (
      <button className="link" onClick={() => loadDetail(r.AccountCode)}>{r.AccountCode}</button>
    );
  const nameCell = (r: BalanceRow) =>
    r.Computed ? (
      <em title={t('report.computedHint')}>{t(`report.computed.${r.Computed}`)}</em>
    ) : (
      r.AccountName
    );

  const tabs: { id: Tab; label: string }[] = [
    { id: 'trial', label: t('ledger.trial') },
    { id: 'balance', label: t('report.balance') },
    { id: 'income', label: t('report.income') },
    { id: 'detail', label: t('report.detail') },
  ];

  // ── Trial balance totals ──
  const tbDebit = sumUnits(tb.map((r) => toUnits(r.Debit)));
  const tbCredit = sumUnits(tb.map((r) => toUnits(r.Credit)));
  const tbDiff = tbDebit - tbCredit;

  // ── Balance sheet sections ──
  const bsSections: { type: AccountType; rows: BalanceRow[]; total: bigint }[] = (
    ['asset', 'liability', 'equity'] as AccountType[]
  ).map((type) => {
    const rows = sheet.filter((r) => r.AccountType === type);
    return { type, rows, total: sumUnits(rows.map(natural)) };
  });
  const totalAssets = bsSections[0].total;
  const totalLiabEquity = bsSections[1].total + bsSections[2].total;
  const bsDiff = totalAssets - totalLiabEquity;

  // ── Income statement sections ──
  const isSections: { type: AccountType; rows: BalanceRow[]; total: bigint }[] = (
    ['income', 'expense'] as AccountType[]
  ).map((type) => {
    const rows = income.filter((r) => r.AccountType === type);
    return { type, rows, total: sumUnits(rows.map(natural)) };
  });
  const netIncome = isSections[0].total - isSections[1].total;

  const sectionTable = (
    sections: { type: AccountType; rows: BalanceRow[]; total: bigint }[],
    totalLabel: (type: AccountType) => string,
  ) =>
    sections.map((s) => (
      <Fragment key={s.type}>
        <tr className="report-section">
          <th colSpan={3}>{t(`chart.type.${s.type}`)}</th>
        </tr>
        {s.rows.map((r) => (
          <tr key={rowKey(r)}>
            <td>{codeCell(r)}</td>
            <td>{nameCell(r)}</td>
            <td className="num">{fmtUnits(natural(r))}</td>
          </tr>
        ))}
        <tr className="report-subtotal">
          <td />
          <td>{totalLabel(s.type)}</td>
          <td className="num">{fmtUnits(s.total)}</td>
        </tr>
      </Fragment>
    ));

  return (
    <div className="page">
      <main className="content">
        <div className="list-head">
          <h2>{t('nav.reports')}</h2>
          <span className="muted">{year} · {asOf}</span>
        </div>

        <div className="report-tabs">
          {tabs.map((x) => (
            <button
              key={x.id}
              className={`pill ${tab === x.id ? 'active' : ''}`}
              onClick={() => setTab(x.id)}
            >
              {x.label}
            </button>
          ))}
        </div>

        {error && <div className="error">{error}</div>}
        {loading && tab !== 'detail' && <p className="muted">{t('common.loading')}</p>}

        {!loading && tab === 'trial' && (
          <section className="card list-card">
            <p className="muted report-hint">{t('report.trialHint')}</p>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('ledger.account')}</th>
                  <th>{t('doc.name')}</th>
                  <th>{t('chart.type')}</th>
                  <th className="num">{t('ledger.debit')}</th>
                  <th className="num">{t('ledger.credit')}</th>
                  <th className="num">{t('chart.net')}</th>
                </tr>
              </thead>
              <tbody>
                {tb.map((r) => (
                  <tr key={rowKey(r)}>
                    <td>{codeCell(r)}</td>
                    <td>{nameCell(r)}</td>
                    <td>{t(`chart.type.${r.AccountType}`)}</td>
                    <td className="num">{fmt(r.Debit)}</td>
                    <td className="num">{fmt(r.Credit)}</td>
                    <td className="num">{fmtUnits(netUnits(r))}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="report-total">
                  <td />
                  <td>{t('report.total')}</td>
                  <td />
                  <td className="num">{fmtUnits(tbDebit)}</td>
                  <td className="num">{fmtUnits(tbCredit)}</td>
                  <td className="num">{fmtUnits(tbDiff)}</td>
                </tr>
              </tfoot>
            </table>
            <BalanceCheck diff={tbDiff} okText={t('report.balanced')} badText={t('report.unbalanced')} />
          </section>
        )}

        {!loading && tab === 'balance' && (
          <section className="card list-card">
            <p className="muted report-hint">{t('report.balanceHint')}</p>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('ledger.account')}</th>
                  <th>{t('doc.name')}</th>
                  <th className="num">{t('report.endBalance')}</th>
                </tr>
              </thead>
              <tbody>
                {sectionTable(bsSections, (type) => `${t(`chart.type.${type}`)} · ${t('report.total')}`)}
              </tbody>
              <tfoot>
                <tr className="report-total">
                  <td />
                  <td>{t('report.totalAssets')}</td>
                  <td className="num">{fmtUnits(totalAssets)}</td>
                </tr>
                <tr className="report-total">
                  <td />
                  <td>{t('report.totalLiabEquity')}</td>
                  <td className="num">{fmtUnits(totalLiabEquity)}</td>
                </tr>
              </tfoot>
            </table>
            <BalanceCheck diff={bsDiff} okText={t('report.balanced')} badText={t('report.bsUnbalanced')} />
          </section>
        )}

        {!loading && tab === 'income' && (
          <section className="card list-card">
            <p className="muted report-hint">{t('report.incomeHint')}</p>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('ledger.account')}</th>
                  <th>{t('doc.name')}</th>
                  <th className="num">{t('report.activity')}</th>
                </tr>
              </thead>
              <tbody>
                {sectionTable(isSections, (type) =>
                  type === 'income' ? t('report.totalIncome') : t('report.totalExpense'),
                )}
              </tbody>
              <tfoot>
                <tr className="report-total">
                  <td />
                  <td>{t('report.netIncome')}</td>
                  <td className="num">{fmtUnits(netIncome)}</td>
                </tr>
              </tfoot>
            </table>
          </section>
        )}

        {tab === 'detail' && (
          <section className="card list-card">
            <header className="list-head">
              <h3>
                {t('report.detail')}
                {detailCode && ` · ${detail ? `${detail.AccountCode} ${detail.AccountName}` : detailCode}`}
              </h3>
              <button className="ghost" onClick={() => setTab('trial')}>{t('common.back')}</button>
            </header>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('report.period')}</th>
                  <th className="num">{t('report.activity')} · {t('ledger.debit')}</th>
                  <th className="num">{t('report.activity')} · {t('ledger.credit')}</th>
                  <th className="num">{t('report.closing')} · {t('ledger.debit')}</th>
                  <th className="num">{t('report.closing')} · {t('ledger.credit')}</th>
                  <th className="num">{t('report.endBalance')}</th>
                </tr>
              </thead>
              <tbody>
                {detailCode && !detail && !error && (
                  <tr><td colSpan={6} className="muted">{t('common.loading')}</td></tr>
                )}
                {(!detailCode || (detail && detail.Periods.length === 0)) && (
                  <tr><td colSpan={6} className="muted">{t('report.noDetail')}</td></tr>
                )}
                {detail?.Periods.map((p) => (
                  <tr key={`${p.FiscalYear}-${p.PeriodNo}`}>
                    <td title={`${p.StartDate} ~ ${p.EndDate}`}>
                      {p.FiscalYear}-P{String(p.PeriodNo).padStart(2, '0')}
                      <span className="muted"> · {p.StartDate} ~ {p.EndDate}</span>
                    </td>
                    <td className="num">{fmt(p.Debit)}</td>
                    <td className="num">{fmt(p.Credit)}</td>
                    <td className="num">{fmt(p.ClosingDebit)}</td>
                    <td className="num">{fmt(p.ClosingCredit)}</td>
                    <td className="num">{fmt(p.Balance)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        )}
      </main>
    </div>
  );
}

/** "Balanced" badge, or the difference when a report does not tie out. */
function BalanceCheck({ diff, okText, badText }: { diff: bigint; okText: string; badText: string }) {
  return diff === 0n ? (
    <p className="report-check ok">✓ {okText}</p>
  ) : (
    <p className="report-check bad">⚠ {badText} {fmtUnits(diff < 0n ? -diff : diff)}</p>
  );
}
