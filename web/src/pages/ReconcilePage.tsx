import { useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  completeReconciliation,
  discardReconciliation,
  getReconciliation,
  listBankAccounts,
  listChartAccounts,
  listReconciliations,
  reopenReconciliation,
  setReconciliationCleared,
  startReconciliation,
  updateReconciliation,
} from '../lib/api';
import { postableAccounts } from '../lib/accounts';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { useLeaveGuard } from '../lib/leaveGuard';
import { useLatest } from '../lib/latest';
import { useLang } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import ChequeTag from '../components/ChequeTag';
import { todayStr } from '../lib/fiscalYear';
import type { ComboOption } from '../components/Combobox';
import type { BankAccount, ChartAccount, RecLine, RecReport, Reconciliation } from '../lib/types';
import { useRefreshOnFocus } from '../lib/refresh';
import { confirm } from '../ui';
import { getItem, setItem } from '../lib/storage';

/** Last day of the month before `iso` (a typical statement date). */
function lastMonthEnd(iso: string): string {
  const d = new Date(`${iso.slice(0, 7)}-01T00:00:00Z`);
  d.setUTCDate(0);
  return d.toISOString().slice(0, 10);
}

/**
 * The statement date after `last` (YYYY-MM-DD): a month-end statement is
 * followed by the next month's end (2026-01-31 → 2026-02-28); a statement
 * cut mid-month keeps its day (2026-01-15 → 2026-02-15, clamped to the
 * month's last day).
 */
export function nextStatementDate(last: string): string {
  const [y, m, d] = last.split('-').map(Number);
  const daysIn = (yy: number, mm: number) => new Date(Date.UTC(yy, mm, 0)).getUTCDate(); // mm 1-based
  const ny = m === 12 ? y + 1 : y;
  const nm = m === 12 ? 1 : m + 1;
  const day = d === daysIn(y, m) ? daysIn(ny, nm) : Math.min(d, daysIn(ny, nm));
  return `${ny}-${String(nm).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
}

/** The latest date on or before `iso` falling on day `day` of a month (clamped to the month's end). */
export function lastStatementDay(iso: string, day: number): string {
  const [y, m, d] = iso.split('-').map(Number);
  const daysIn = (yy: number, mm: number) => new Date(Date.UTC(yy, mm, 0)).getUTCDate();
  let yy = y, mm = m;
  if (Math.min(day, daysIn(y, m)) > d) { // this month's statement is still to come
    mm = m === 1 ? 12 : m - 1;
    yy = m === 1 ? y - 1 : y;
  }
  const dd = Math.min(day, daysIn(yy, mm));
  return `${yy}-${String(mm).padStart(2, '0')}-${String(dd).padStart(2, '0')}`;
}

/**
 * The default statement date: the one after the last completed
 * reconciliation; else a card's latest statement day; else last month's end.
 */
function defaultStatementDate(history: Reconciliation[], account?: BankAccount): string {
  const last = history.find((r) => r.status === 'completed');
  if (last) return nextStatementDate(last.statement_date);
  if (account?.kind === 'credit_card' && account.statement_day) return lastStatementDay(todayStr(), account.statement_day);
  return lastMonthEnd(todayStr());
}

const money = (s: string) => fmtUnits(toUnits(s));
const moneyU = (u: bigint) => fmtUnits(u);

/** Remembered here: last reconciled account, isolated per company. */
const lastAccountKey = (companyID: string) => `citus.recon.lastAccount.${companyID}`;

/**
 * Standalone bank reconciliation page — Sage-style two-step flow:
 *   1) Begin: pick an account and enter the statement's ending balance plus
 *      any bank-side adjustments (service charge / interest earned).
 *   2) Reconcile: tick the cleared withdrawals and deposits side by side
 *      until the difference is zero, then finish.
 *
 * The last used account is remembered per company so returning users land on
 * the same account.
 */
export default function ReconcilePage() {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();

  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  const [chart, setChart] = useState<ChartAccount[]>([]);
  const [accountID, setAccountID] = useState(params.get('account') ?? '');

  // Begin form
  const [stmtDate, setStmtDate] = useState(lastMonthEnd(todayStr()));
  const [stmtBal, setStmtBal] = useState('');
  const [serviceCharge, setServiceCharge] = useState('');
  const [serviceAccount, setServiceAccount] = useState('');
  const [interest, setInterest] = useState('');
  const [interestAccount, setInterestAccount] = useState('');

  const [history, setHistory] = useState<Reconciliation[]>([]);
  const [report, setReport] = useState<RecReport | null>(null);
  const [hideAfter, setHideAfter] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [loading, setLoading] = useState(true);
  /** Something was typed in the first step. */
  const [begun, setBegun] = useState(false);

  // What is shown belongs to the report's own account.
  const account = accounts.find((a) => a.id === (report?.account_id ?? accountID));
  // A credit card is reconciled like a bank account; amounts stay
  // ledger-signed on the wire, and the page shows what is owed (sg flips).
  const card = account?.kind === 'credit_card';
  const sg = (u: bigint) => (card ? -u : u);
  const shown = (s: string) => moneyU(sg(toUnits(s)));
  const editing = report?.status === 'draft';
  const latestCompleted = history.find((r) => r.status === 'completed');

  const toOptions = (type: ChartAccount['type']): ComboOption[] =>
    postableAccounts(chart, { types: [type], bank: false }).map((a) => ({
      value: a.code,
      label: `${a.code} · ${a.name}`,
      keywords: a.name,
    }));
  const expenseAccounts = useMemo(() => toOptions('expense'), [chart]);
  const incomeAccounts = useMemo(() => toOptions('income'), [chart]);

  async function run<T>(fn: () => Promise<T>, act = false): Promise<T | undefined> {
    setBusy(true); setError(''); setOk('');
    try {
      return await fn();
    } catch (e) {
      if (act) await look().catch(() => {});
      setError(e instanceof Error ? e.message : String(e));
      return undefined;
    } finally {
      setBusy(false);
    }
  }

  // Load accounts + chart; remember the last account for this company.
  useEffect(() => {
    let alive = true;
    setLoading(true);
    Promise.all([listBankAccounts(companyID), listChartAccounts(companyID)])
      .then(([accs, ch]) => {
        if (!alive) return;
        setAccounts(accs ?? []);
        setChart(ch ?? []);
        const wanted = params.get('account') || getItem(lastAccountKey(companyID)) || '';
        const pick = accs?.find((a) => a.id === wanted) ?? accs?.[0];
        if (pick) setAccountID(pick.id);
      })
      .catch((e) => setError(e instanceof Error ? e.message : t('common.loadFailed')))
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // Remember account selection.
  useEffect(() => {
    if (accountID) setItem(lastAccountKey(companyID), accountID);
  }, [accountID, companyID]);

  // Load the account's reconciliation history; open a draft if present.
  const latest = useLatest();
  async function reload(openID?: string, keepTyped = false) {
    // An answer that comes after another account was picked is dropped.
    const live = latest();
    const acc = accounts.find((a) => a.id === accountID);
    const sg = (u: bigint) => (acc?.kind === 'credit_card' ? -u : u);
    const list = await listReconciliations(companyID, accountID);
    if (!live()) return;
    setHistory(list);
    const id = openID ?? list.find((r) => r.status === 'draft')?.id;
    if (id) {
      const rep = await getReconciliation(companyID, id);
      if (!live()) return;
      setReport(rep);
      setBegun(false);
      if (keepTyped) return;
      setStmtDate(rep.statement_date);
      setStmtBal(plainUnits(sg(toUnits(rep.statement_balance))));
      setServiceCharge(rep.service_charge && toUnits(rep.service_charge) !== 0n ? plainUnits(toUnits(rep.service_charge)) : '');
      setServiceAccount(rep.service_charge_account ?? '');
      setInterest(rep.interest_earned && toUnits(rep.interest_earned) !== 0n ? plainUnits(toUnits(rep.interest_earned)) : '');
      setInterestAccount(rep.interest_account ?? '');
    } else {
      setReport(null);
      setBegun(false);
      // A new reconciliation starts where the last one ended.
      setStmtDate(defaultStatementDate(list, acc));
    }
  }

  /** After a failed action, which may have been done all the same: show what is there, and keep what was typed. */
  async function look() {
    if (report) {
      await reload(report.id, true).catch(() => reload());
      return;
    }
    const list = await listReconciliations(companyID, accountID);
    const draft = list.find((r) => r.status === 'draft');
    if (draft) await reload(draft.id);
    else setHistory(list);
  }

  useEffect(() => {
    setBegun(false);
    setReport(null); setHistory([]); setError(''); setOk('');
    setStmtDate(lastMonthEnd(todayStr())); setStmtBal('');
    setServiceCharge(''); setServiceAccount('');
    setInterest(''); setInterestAccount('');
    // Wait for the account list: the default statement date depends on the
    // account (a card's statement day).
    if (accountID && accounts.length > 0) run(() => reload());
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, accountID, accounts]);

  // Back after a while: what others posted or ticked. What was typed stays.
  useRefreshOnFocus(() => {
    if (busy || loading || !accountID || (!report && begun)) return;
    (report ? reload(report.id, statementChanged).catch(() => reload()) : reload()).catch(() => {});
  });

  function input() {
    return {
      statement_date: stmtDate,
      statement_balance: plainUnits(sg(toUnits(stmtBal.trim() || '0'))),
      service_charge: serviceCharge.trim() || '0',
      service_charge_account: serviceAccount,
      interest_earned: interest.trim() || '0',
      interest_account: interestAccount,
    };
  }

  async function begin() {
    await run(async () => {
      const r = await startReconciliation(companyID, accountID, input());
      await reload(r.id);
    }, true);
  }

  async function saveStatement() {
    if (!report) return;
    await run(async () => {
      await updateReconciliation(companyID, report.id, input());
      await reload(report.id);
    }, true);
  }

  async function tick(ids: string[], cleared: boolean) {
    if (!report || ids.length === 0) return;
    await run(async () => {
      await setReconciliationCleared(companyID, report.id, ids, cleared);
      await reload(report.id, statementChanged);
    }, true);
  }

  async function complete() {
    if (!report) return;
    await run(async () => {
      await completeReconciliation(companyID, report.id);
      await reload(report.id);
      setOk(t('recon.completed'));
    }, true);
  }

  async function discard() {
    if (!report || !(await confirm({ title: t('recon.discard'), body: t('recon.discardConfirm'), confirmLabel: t('recon.discard'), danger: true }))) return;
    await run(async () => {
      await discardReconciliation(companyID, report.id);
      await reload();
    }, true);
  }

  async function undoLast() {
    if (!latestCompleted || !(await confirm({ title: t('recon.undoLast'), body: t('recon.reopenConfirm').replace('{date}', latestCompleted.statement_date), confirmLabel: t('recon.reopen'), danger: true }))) return;
    await run(async () => {
      await reopenReconciliation(companyID, latestCompleted.id);
      await reload(latestCompleted.id);
    }, true);
  }

  // Draft lines split into withdrawals (negative) and deposits (positive).
  // The backend already limits candidates to the statement date; hideAfter is
  // kept as a view toggle for parity with the reference UI.
  const lines = useMemo<RecLine[]>(() => {
    if (!report) return [];
    const all = editing ? [...report.lines, ...report.outstanding] : report.lines;
    const filtered = hideAfter ? all.filter((l) => l.date <= report.statement_date) : all;
    return filtered.slice().sort((a, b) => a.date.localeCompare(b.date) || a.entry_no - b.entry_no);
  }, [report, editing, hideAfter]);
  const withdrawals = lines.filter((l) => toUnits(l.amount) < 0n);
  const deposits = lines.filter((l) => toUnits(l.amount) > 0n);

  const diff = report ? toUnits(report.difference) : 0n;
  const statementChanged = !!report && editing &&
    (stmtDate !== report.statement_date ||
      sg(toUnits(stmtBal)) !== toUnits(report.statement_balance) ||
      toUnits(serviceCharge || '0') !== toUnits(report.service_charge || '0') ||
      toUnits(interest || '0') !== toUnits(report.interest_earned || '0'));

  useLeaveGuard(statementChanged || (!report && begun));

  if (loading) {
    return <div className="page"><main className="content"><p className="muted">{t('common.loading')}</p></main></div>;
  }

  const base = `/c/${companyID}`;

  return (
    <div className="page">
      <main className="content recon-page">
        <div className="list-head">
          <div>
            <h1>{report ? `${card ? t('recon.titleCard') : t('recon.title')} — ${account?.name ?? ''}` : t('recon.begin.title')}</h1>
            {report && <p className="muted">{t('recon.forPeriod').replace('{date}', report.statement_date)}</p>}
          </div>
          <Link to={`${base}/bank`} className="ghost">← {t('nav.bank')}</Link>
        </div>

        {!report && (
          /* ── Begin Reconciliation ──────────────────────────────────── */
          <section className="card recon-begin">
            <p className="muted">{t('recon.begin.intro')}</p>
            <div className="form-row">
              <label className="grow">
                {t('recon.selectAccount')}
                <select value={accountID} disabled={busy} onChange={(e) => setAccountID(e.target.value)}>
                  <optgroup label={t('bank.account')}>
                    {accounts.filter((a) => a.kind !== 'credit_card').map((a) => <option key={a.id} value={a.id}>{a.account_number ? `${a.account_number} · ${a.name}` : a.name}</option>)}
                  </optgroup>
                  {accounts.some((a) => a.kind === 'credit_card') && (
                    <optgroup label={t('card.section')}>
                      {accounts.filter((a) => a.kind === 'credit_card').map((a) => <option key={a.id} value={a.id}>{a.account_number ? `${a.account_number} · ${a.name}` : a.name}</option>)}
                    </optgroup>
                  )}
                </select>
              </label>
              {latestCompleted && (
                <span className="muted small">{t('recon.lastReconciled').replace('{date}', latestCompleted.statement_date)}</span>
              )}
            </div>

            <div className="recon-begin-grid" onChange={() => setBegun(true)}>
              <div className="card recon-begin-fields">
                <label>
                  {t('recon.statementDate')}
                  <input type="date" value={stmtDate} onChange={(e) => setStmtDate(e.target.value)} />
                </label>
                <div className="recon-money-row">
                  <span className="muted">{card ? t('recon.card.beginningOwed') : t('recon.beginning')}</span>
                  {/* Opening = the last reconciled statement's ending balance (0 for the first). */}
                  <b>{shown(latestCompleted?.statement_balance ?? '0')} {account?.currency ?? ''}</b>
                </div>
                <label>
                  {card ? t('recon.card.endingOwed') : t('recon.ending')} ({account?.currency ?? ''})
                  <input className="num" value={stmtBal} onChange={(e) => setStmtBal(e.target.value)} placeholder="0.00" inputMode="decimal" />
                </label>
              </div>

              <div className="card recon-adjust">
                <label>
                  {card ? t('recon.card.fees') : t('recon.serviceCharge')} ({account?.currency ?? ''})
                  <input className="num" value={serviceCharge} onChange={(e) => setServiceCharge(e.target.value)} placeholder="0.00" inputMode="decimal" />
                </label>
                <select value={serviceAccount} onChange={(e) => setServiceAccount(e.target.value)} title={card ? t('recon.card.feesHint') : t('recon.serviceChargeHint')}>
                  <option value="">—</option>
                  {expenseAccounts.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </select>
                <label>
                  {card ? t('recon.card.credits') : t('recon.interestEarned')} ({account?.currency ?? ''})
                  <input className="num" value={interest} onChange={(e) => setInterest(e.target.value)} placeholder="0.00" inputMode="decimal" />
                </label>
                <select value={interestAccount} onChange={(e) => setInterestAccount(e.target.value)} title={card ? t('recon.card.creditsHint') : t('recon.interestHint')}>
                  <option value="">—</option>
                  {incomeAccounts.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </select>
                <p className="muted small">{card
                  ? `${t('recon.card.feesHint')} · ${t('recon.card.creditsHint')}`
                  : `${t('recon.serviceChargeHint')} · ${t('recon.interestHint')}`}</p>
              </div>
            </div>

            <div className="entry-actions">
              {latestCompleted && <button className="ghost" disabled={busy} onClick={undoLast}>{t('recon.undoLast')}</button>}
              <button className="ghost" disabled={busy} onClick={() => setStmtBal('')}>{t('recon.locateDiff')}</button>
              <div className="totals" />
              <button className="primary" disabled={busy || !stmtDate || !accountID} onClick={begin}>{t('recon.continue')}</button>
            </div>
          </section>
        )}

        {report && (
          /* ── Reconcile: two columns of tickable lines ─────────────── */
          <section className="card recon-sheet">
            <div className="recon-toolbar">
              <label className="recon-check-inline">
                <input type="checkbox" checked={hideAfter} onChange={(e) => setHideAfter(e.target.checked)} />
                {t('recon.hideAfter')}
              </label>
              {editing && (
                <div className="scope-tabs">
                  <button className="pill" disabled={busy} onClick={() => tick(withdrawals.concat(deposits).map((l) => l.line_id), true)}>{t('recon.markAll')}</button>
                  <button className="pill" disabled={busy} onClick={() => tick(withdrawals.concat(deposits).map((l) => l.line_id), false)}>{t('recon.unmarkAll')}</button>
                </div>
              )}
            </div>

            {editing && (
              <div className="form-row recon-statement-edit">
                <label>{t('recon.statementDate')}<input type="date" value={stmtDate} onChange={(e) => setStmtDate(e.target.value)} /></label>
                <label>{card ? t('recon.card.endingOwed') : t('recon.ending')} ({account?.currency ?? ''})<input className="num" value={stmtBal} onChange={(e) => setStmtBal(e.target.value)} /></label>
                <button className="ghost" disabled={busy || !statementChanged} onClick={saveStatement}>{t('recon.saveStatement')}</button>
              </div>
            )}

            <div className="recon-columns">
              <ReconColumn
                title={card ? t('recon.card.charges') : t('recon.chequesPayments')}
                lines={withdrawals}
                editing={!!editing}
                busy={busy}
                onTick={tick}
                amountOf={(l) => moneyU(toUnits(l.amount) < 0n ? -toUnits(l.amount) : toUnits(l.amount))}
              />
              <ReconColumn
                title={card ? t('recon.card.payments') : t('recon.depositsCredits')}
                lines={deposits}
                editing={!!editing}
                busy={busy}
                onTick={tick}
                amountOf={(l) => moneyU(toUnits(l.amount))}
              />
            </div>

            {/* ── Summary / proof ───────────────────────────────────── */}
            <div className="recon-bottom">
              <div className="recon-totals">
                <div><span>{card ? t('recon.card.beginningOwed') : t('recon.beginning')}</span><b>{shown(report.opening_balance)}</b></div>
                <div><span>{t('recon.itemsCleared')}</span><b>{moneyU(sg(toUnits(report.cleared_deposits) - toUnits(report.cleared_withdrawals)))}</b></div>
                {/* While drafting the adjustments are pending; on completion they are
                    posted and ticked, so they are part of the items cleared. */}
                {/* A card's fees add to what is owed and its credits reduce it. */}
                {editing && <div><span>{card ? t('recon.card.fees') : t('recon.serviceCharge')}</span><b>{toUnits(report.service_charge) !== 0n && !card ? '-' : ''}{money(report.service_charge)}</b></div>}
                {editing && <div><span>{card ? t('recon.card.credits') : t('recon.interestEarned')}</span><b>{toUnits(report.interest_earned) !== 0n && card ? '-' : ''}{money(report.interest_earned)}</b></div>}
                <div><span>{t('recon.clearedBalanceShort')}</span><b>{shown(report.adjusted_balance)}</b></div>
                <div className={diff === 0n ? 'ok-cell' : 'bad-cell'}><span>{t('recon.differenceShort')}</span><b>{shown(report.difference)}</b></div>
              </div>
              <div className="recon-actions">
                {editing && diff === 0n && !statementChanged && <p className="ok small">{t('recon.balanced')}</p>}
                {editing ? (
                  <>
                    <button className="ghost danger" disabled={busy} onClick={discard}>{t('recon.discard')}</button>
                    <button className="primary" disabled={busy || diff !== 0n || statementChanged} onClick={complete}>{t('recon.reconcileNow')}</button>
                  </>
                ) : (
                  <>
                    {/* A finished card statement offers its payment (pre-filled transfer). */}
                    {card && sg(toUnits(report.statement_balance)) > 0n && (
                      <p className="small">
                        {t('recon.card.due').replace('{amt}', `${shown(report.statement_balance)} ${account?.currency ?? ''}`)}{' '}
                        <Link className="pill" to={`${base}/bank/transfer?to=${encodeURIComponent(accountID)}&amount=${plainUnits(sg(toUnits(report.statement_balance)))}`}>
                          {t('recon.card.payNow')} »
                        </Link>
                      </p>
                    )}
                    <button className="ghost" onClick={() => run(() => reload())}>{t('recon.leave')}</button>
                  </>
                )}
              </div>
            </div>
          </section>
        )}

        {history.length > 0 && !report && (
          <section className="card recon-history">
            <h3>{t('recon.history')}</h3>
            <table className="report">
              <thead><tr><th>{t('recon.statementDate')}</th><th className="num">{t('recon.statementBalance')}</th><th>{t('doc.status')}</th><th /></tr></thead>
              <tbody>
                {history.map((r) => (
                  <tr key={r.id}>
                    <td>{r.statement_date}</td>
                    <td className="num">{shown(r.statement_balance)}</td>
                    <td>{r.status === 'draft' ? <span className="badge-warn">{t('recon.draft')}</span> : <span className="badge-ok">{t('recon.done')}</span>}</td>
                    <td><button className="link" disabled={busy} onClick={() => run(() => reload(r.id))}>{r.status === 'draft' ? t('recon.continue') : t('recon.view')}</button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        )}

        {error && <div className="error">{error}</div>}
        {ok && <div className="ok">{ok}</div>}
      </main>
    </div>
  );
}

/** One tickable column (withdrawals or deposits). */
function ReconColumn({
  title, lines, editing, busy, onTick, amountOf,
}: {
  title: string;
  lines: RecLine[];
  editing: boolean;
  busy: boolean;
  onTick: (ids: string[], cleared: boolean) => void;
  amountOf: (l: RecLine) => string;
}) {
  const { t } = useLang();
  const uncleared = lines.filter((l) => !l.cleared).map((l) => l.line_id);
  return (
    <div className="recon-column">
      <h4>{title}</h4>
      <table className="report recon-grid">
        <thead>
          <tr>
            {editing && (
              <th className="check">
                <input type="checkbox" disabled={busy || lines.length === 0}
                  checked={uncleared.length === 0 && lines.length > 0}
                  onChange={(e) => {
                    // One request for the whole column, not one per line.
                    const targets = e.target.checked ? uncleared : lines.map((l) => l.line_id);
                    onTick(targets, e.target.checked);
                  }} />
              </th>
            )}
            <th>{t('bank.date')}</th>
            <th>{t('recon.entry')}</th>
            <th>{t('bank.desc')}</th>
            <th className="num">{t('bank.amount')}</th>
          </tr>
        </thead>
        <tbody>
          {lines.length === 0 && <tr><td colSpan={editing ? 5 : 4} className="muted">{t('recon.noLines')}</td></tr>}
          {lines.map((l) => (
            <tr key={l.line_id} className={l.cleared && editing ? 'row-active' : ''}>
              {editing && <td className="check"><input type="checkbox" checked={l.cleared} disabled={busy} onChange={(e) => onTick([l.line_id], e.target.checked)} /></td>}
              <td>{l.date}</td>
              <td>{entryNo(l)}</td>
              <td><ChequeTag no={l.cheque_no} />{l.memo}</td>
              <td className="num">{amountOf(l)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
