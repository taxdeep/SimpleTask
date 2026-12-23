import { useEffect, useMemo, useState } from 'react';
import {
  completeReconciliation,
  discardReconciliation,
  getReconciliation,
  listReconciliations,
  reopenReconciliation,
  setReconciliationCleared,
  startReconciliation,
  updateReconciliation,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import ChequeTag from './ChequeTag';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import type { BankAccount, RecLine, RecReport, Reconciliation } from '../lib/types';

/** Last day of the month before `iso` (a typical statement date). */
function lastMonthEnd(iso: string): string {
  const d = new Date(`${iso.slice(0, 7)}-01T00:00:00Z`);
  d.setUTCDate(0);
  return d.toISOString().slice(0, 10);
}

const fmt = (v: string) => fmtUnits(toUnits(v));

/**
 * Bank reconciliation (银行对账) for one bank account.
 *
 * Start with the statement's date and ending balance, tick the ledger lines
 * the bank has cleared until the difference is zero, then complete. Completed
 * statements are listed with a report (cleared items, outstanding items and
 * the book balance); the most recent one can be reopened.
 */
export default function BankReconciliation(props: {
  companyID: string;
  account: BankAccount;
  /** Changes when the account's transactions change, to reload. */
  version: number;
}) {
  const { companyID, account, version } = props;
  const { t } = useLang();
  const [history, setHistory] = useState<Reconciliation[]>([]);
  const [report, setReport] = useState<RecReport | null>(null);
  const [stmtDate, setStmtDate] = useState(() => lastMonthEnd(todayStr()));
  const [stmtBal, setStmtBal] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');

  const draft = history.find((r) => r.status === 'draft');
  const latestCompleted = history.find((r) => r.status === 'completed');
  const editing = report?.status === 'draft';

  async function run<T>(fn: () => Promise<T>): Promise<T | undefined> {
    setBusy(true); setError(''); setOk('');
    try {
      return await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      return undefined;
    } finally {
      setBusy(false);
    }
  }

  async function reload(openID?: string) {
    const list = await listReconciliations(companyID, account.id);
    setHistory(list);
    const id = openID ?? list.find((r) => r.status === 'draft')?.id;
    if (id) {
      const rep = await getReconciliation(companyID, id);
      setReport(rep);
      setStmtDate(rep.statement_date);
      setStmtBal(plainUnits(toUnits(rep.statement_balance)));
    } else {
      setReport(null);
    }
  }

  useEffect(() => {
    setReport(null); setError(''); setOk('');
    setStmtDate(lastMonthEnd(todayStr())); setStmtBal('');
    run(() => reload());
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, account.id, version]);

  // Draft view: every candidate line, cleared or not, by date.
  const lines = useMemo<RecLine[]>(() => {
    if (!report) return [];
    const all = editing ? [...report.lines, ...report.outstanding] : report.lines;
    return all.slice().sort((a, b) => a.date.localeCompare(b.date) || a.entry_no - b.entry_no);
  }, [report, editing]);

  async function start() {
    await run(async () => {
      const r = await startReconciliation(companyID, account.id, { statement_date: stmtDate, statement_balance: stmtBal.trim() || '0' });
      await reload(r.id);
    });
  }

  async function saveStatement() {
    if (!report) return;
    await run(async () => {
      await updateReconciliation(companyID, report.id, { statement_date: stmtDate, statement_balance: stmtBal.trim() || '0' });
      await reload(report.id);
    });
  }

  async function tick(ids: string[], cleared: boolean) {
    if (!report || ids.length === 0) return;
    await run(async () => {
      await setReconciliationCleared(companyID, report.id, ids, cleared);
      await reload(report.id);
    });
  }

  async function complete() {
    if (!report) return;
    await run(async () => {
      await completeReconciliation(companyID, report.id);
      await reload(report.id);
      setOk(t('recon.completed'));
    });
  }

  async function discard() {
    if (!report || !window.confirm(t('recon.discardConfirm'))) return;
    await run(async () => {
      await discardReconciliation(companyID, report.id);
      await reload();
    });
  }

  async function reopen(r: Reconciliation) {
    if (!window.confirm(t('recon.reopenConfirm').replace('{date}', r.statement_date))) return;
    await run(async () => {
      await reopenReconciliation(companyID, r.id);
      await reload(r.id);
    });
  }

  const diff = report ? toUnits(report.difference) : 0n;
  const statementChanged = !!report && editing &&
    (stmtDate !== report.statement_date || toUnits(stmtBal) !== toUnits(report.statement_balance));
  const uncleared = editing && report ? report.outstanding.map((l) => l.line_id) : [];

  return (
    <section className="card list-card recon">
      <header className="list-head">
        <h2>{t('recon.title')} — {account.name}</h2>
        {report && !editing && (
          <button className="ghost" onClick={() => run(() => reload())}>{t('alloc.close')}</button>
        )}
      </header>

      {/* ── Start ── */}
      {!draft && !report && (
        <div className="form-row recon-start">
          <label>{t('recon.statementDate')}
            <input type="date" value={stmtDate} onChange={(e) => setStmtDate(e.target.value)} />
          </label>
          <label>{t('recon.statementBalance')} ({account.currency})
            <input className="num" value={stmtBal} onChange={(e) => setStmtBal(e.target.value)} placeholder="0.00" inputMode="decimal" />
          </label>
          <button className="primary" disabled={busy || !stmtDate} onClick={start}>{t('recon.start')}</button>
          {latestCompleted && (
            <span className="muted small">
              {t('recon.lastDone').replace('{date}', latestCompleted.statement_date).replace('{bal}', fmt(latestCompleted.statement_balance))}
            </span>
          )}
        </div>
      )}

      {report && (
        <>
          {/* ── Statement and totals ── */}
          {editing ? (
            <div className="form-row recon-start">
              <label>{t('recon.statementDate')}
                <input type="date" value={stmtDate} onChange={(e) => setStmtDate(e.target.value)} />
              </label>
              <label>{t('recon.statementBalance')} ({account.currency})
                <input className="num" value={stmtBal} onChange={(e) => setStmtBal(e.target.value)} inputMode="decimal" />
              </label>
              <button className="ghost" disabled={busy || !statementChanged} onClick={saveStatement}>{t('recon.saveStatement')}</button>
            </div>
          ) : (
            <p className="muted">
              {t('recon.statementDate')} {report.statement_date} · {t('recon.statementBalance')} {fmt(report.statement_balance)} {account.currency}
              {' · '}{t('recon.completedAt')} {report.completed_at.slice(0, 16)}
            </p>
          )}

          <div className="recon-summary">
            <div><span>{t('recon.opening')}</span><b>{fmt(report.opening_balance)}</b></div>
            <div><span>+ {t('recon.clearedDeposits')}</span><b>{fmt(report.cleared_deposits)}</b></div>
            <div><span>− {t('recon.clearedWithdrawals')}</span><b>{fmt(report.cleared_withdrawals)}</b></div>
            <div><span>= {t('recon.clearedBalance')}</span><b>{fmt(report.cleared_balance)}</b></div>
            <div><span>{t('recon.statementBalance')}</span><b>{fmt(report.statement_balance)}</b></div>
            <div className={diff === 0n ? 'ok-cell' : 'bad-cell'}><span>{t('recon.difference')}</span><b>{fmt(report.difference)}</b></div>
          </div>

          {/* ── Lines ── */}
          <h4 className="list-sub">{editing ? t('recon.tickLines') : t('recon.clearedLines')}</h4>
          <table className="report">
            <thead>
              <tr>
                {editing && (
                  <th className="check">
                    <input
                      type="checkbox"
                      title={t('recon.tickAll')}
                      checked={uncleared.length === 0 && lines.length > 0}
                      disabled={busy || lines.length === 0}
                      onChange={(e) => tick(e.target.checked ? uncleared : report.lines.map((l) => l.line_id), e.target.checked)}
                    />
                  </th>
                )}
                <th>{t('bank.date')}</th>
                <th>{t('recon.entry')}</th>
                <th>{t('bank.desc')}</th>
                <th className="num">{t('bank.deposit')}</th>
                <th className="num">{t('bank.withdraw')}</th>
              </tr>
            </thead>
            <tbody>
              {lines.length === 0 && <tr><td colSpan={6} className="muted">{t('recon.noLines')}</td></tr>}
              {lines.map((l) => {
                const amt = toUnits(l.amount);
                return (
                  <tr key={l.line_id} className={l.cleared && editing ? 'row-active' : ''}>
                    {editing && (
                      <td className="check">
                        <input type="checkbox" checked={l.cleared} disabled={busy} onChange={(e) => tick([l.line_id], e.target.checked)} />
                      </td>
                    )}
                    <td>{l.date}</td>
                    <td>{entryNo(l)}</td>
                    <td><ChequeTag no={l.cheque_no} />{l.memo}</td>
                    <td className="num">{amt > 0n ? fmtUnits(amt) : ''}</td>
                    <td className="num">{amt < 0n ? fmtUnits(-amt) : ''}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>

          {editing ? (
            <div className="entry-actions">
              <button className="ghost" disabled={busy} onClick={discard}>{t('recon.discard')}</button>
              <span className="muted small">{t('recon.hint')}</span>
              <div className="totals" />
              <button className="primary" disabled={busy || diff !== 0n || statementChanged} onClick={complete}>{t('recon.complete')}</button>
            </div>
          ) : (
            <>
              <h4 className="list-sub">{t('recon.outstanding')}</h4>
              <table className="report">
                <tbody>
                  {report.outstanding.length === 0 && <tr><td colSpan={5} className="muted">{t('recon.noOutstanding')}</td></tr>}
                  {report.outstanding.map((l) => {
                    const amt = toUnits(l.amount);
                    return (
                      <tr key={l.line_id}>
                        <td>{l.date}</td>
                        <td>{entryNo(l)}</td>
                        <td><ChequeTag no={l.cheque_no} />{l.memo}</td>
                        <td className="num">{amt > 0n ? fmtUnits(amt) : ''}</td>
                        <td className="num">{amt < 0n ? fmtUnits(-amt) : ''}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
              <ReconProof report={report} />
            </>
          )}
        </>
      )}

      {/* ── History ── */}
      {history.length > 0 && (
        <>
          <h4 className="list-sub">{t('recon.history')}</h4>
          <table className="report">
            <thead>
              <tr>
                <th>{t('recon.statementDate')}</th>
                <th className="num">{t('recon.statementBalance')}</th>
                <th className="num">{t('recon.clearedCount')}</th>
                <th>{t('doc.status')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {history.map((r) => (
                <tr key={r.id} className={report?.id === r.id ? 'row-active' : ''}>
                  <td>{r.statement_date}</td>
                  <td className="num">{fmt(r.statement_balance)}</td>
                  <td className="num">{r.cleared_count}</td>
                  <td>
                    {r.status === 'draft'
                      ? <span className="badge-warn">{t('recon.draft')}</span>
                      : <span className="badge-ok">{t('recon.done')}</span>}
                  </td>
                  <td className="num">
                    <button className="link" disabled={busy} onClick={() => run(() => reload(r.id))}>
                      {r.status === 'draft' ? t('recon.continue') : t('recon.view')}
                    </button>
                    {r.id === latestCompleted?.id && !draft && (
                      <> · <button className="link" disabled={busy} onClick={() => reopen(r)}>{t('recon.reopen')}</button></>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}

      {error && <div className="error">{error}</div>}
      {ok && <div className="ok">{ok}</div>}
    </section>
  );
}

/** Statement balance + outstanding items = book balance at the statement date. */
function ReconProof({ report }: { report: RecReport }) {
  const { t } = useLang();
  const adjusted = toUnits(report.statement_balance) + toUnits(report.outstanding_deposits) - toUnits(report.outstanding_withdrawals);
  const book = toUnits(report.book_balance);
  return (
    <table className="report recon-proof">
      <tbody>
        <tr><td>{t('recon.statementBalance')}</td><td className="num">{fmt(report.statement_balance)}</td></tr>
        <tr><td>+ {t('recon.outDeposits')}</td><td className="num">{fmt(report.outstanding_deposits)}</td></tr>
        <tr><td>− {t('recon.outWithdrawals')}</td><td className="num">{fmt(report.outstanding_withdrawals)}</td></tr>
        <tr className="report-subtotal"><td>= {t('recon.adjusted')}</td><td className="num">{fmtUnits(adjusted)}</td></tr>
        <tr><td>{t('recon.book')}</td><td className="num">{fmtUnits(book)}</td></tr>
        <tr className="report-total">
          <td>{adjusted === book ? `✓ ${t('recon.agrees')}` : `⚠ ${t('recon.disagrees')}`}</td>
          <td className="num">{fmtUnits(adjusted - book)}</td>
        </tr>
      </tbody>
    </table>
  );
}
