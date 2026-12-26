import { Fragment, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { listPeriods, setPeriodStatus, yearEndClose, monthEndClose, openFiscalYear } from '../lib/api';
import { useFiscalYear } from '../lib/useFiscalYear';
import { useLang } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import { revaluationDue } from '../lib/revaluation';
import type { PeriodInfo } from '../lib/types';
import { useRefreshOnFocus } from '../lib/refresh';
import { confirm } from '../ui';

const statusLabel: Record<PeriodInfo['status'], string> = {
  open: 'open', locked: 'locked', closed: 'closed',
};

/**
 * The label key for advancing a period one step forward, or null when it is
 * already closed. Returns the i18n key, so the caller can render it directly.
 */
function advanceKey(status: PeriodInfo['status']): 'period.advance.locked' | 'period.advance.closed' | null {
  if (status === 'open') return 'period.advance.locked';
  if (status === 'locked') return 'period.advance.closed';
  return null;
}

/**
 * Accounting periods page: list every period with its lifecycle status and
 * advance open → locked → closed. Also runs year-end close (zero income and
 * expense into retained earnings and close every period of the year).
 */
export default function PeriodsPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [periods, setPeriods] = useState<PeriodInfo[]>([]);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);
  const { year: currentYear } = useFiscalYear(companyID);
  // The year the year-end button acts on. Several years are listed (the next
  // one is created ahead of time, past ones can be opened), so it is chosen
  // explicitly instead of guessing from the list.
  const [closeYear, setCloseYear] = useState<number | null>(null);
  const [openYear, setOpenYear] = useState('');

  async function refresh() {
    try {
      const list = await listPeriods(companyID);
      setPeriods(list ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  useRefreshOnFocus(() => {
    if (!busy) listPeriods(companyID).then((list) => setPeriods(list ?? [])).catch(() => {});
  });

  async function handleAdvance(p: PeriodInfo) {
    const next = p.status === 'open' ? 'locked' as const : 'closed' as const;
    if (p.status === 'closed') return;
    if (!(await confirm({ title: `${p.fiscal_year}-P${p.period_no}`, body: `${statusLabel[p.status]} → ${statusLabel[next]}`, confirmLabel: statusLabel[next], danger: next === 'closed' }))) return;
    setError(''); setOk(''); setBusy(true);
    try {
      await setPeriodStatus(companyID, p.id, next);
      setOk(`${p.fiscal_year}-P${p.period_no} → ${statusLabel[next]} ✓`);
      await refresh();
    } catch (e) {
      await refresh(); // it may have been done all the same
      setError(e instanceof Error ? e.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  /** What closing on a date should be reminded of; the close itself is not held up. */
  async function withReminder(what: string, date?: string): Promise<string> {
    const due = date ? await revaluationDue(companyID, date).catch(() => '' as const) : '';
    return due ? `${what} — ${t(`reval.due.${due}`).replace('{date}', date!)}` : what;
  }

  async function handleYearEnd() {
    const year = closeYear ?? currentYear;
    const end = periods.filter((p) => p.fiscal_year === year && p.status === 'open').map((p) => p.end_date).sort().pop();
    if (!(await confirm({ title: `${t('period.yearEnd')}?`, body: await withReminder(String(year), end), confirmLabel: t('period.yearEnd') }))) return;
    setError(''); setOk(''); setBusy(true);
    try {
      const res = await yearEndClose(companyID, year);
      setOk(res.entry_id ? `${t('period.yearEnd')} ✓ ${t('periods.entryNo')} ${entryNo(res)}` : `${t('period.yearEnd')}（${t('period.nothing')}）`);
      await refresh();
    } catch (e) {
      await refresh(); // it may have been done all the same
      setError(e instanceof Error ? e.message : t('periods.yearEndFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleMonthClose(p: PeriodInfo) {
    if (!(await confirm({ title: `${t('period.monthClose')}?`, body: await withReminder(`${p.fiscal_year}-P${p.period_no}`, p.end_date), confirmLabel: t('period.monthClose') }))) return;
    setError(''); setOk(''); setBusy(true);
    try {
      const res = await monthEndClose(companyID, p.id);
      setOk(res.entry_id ? `${t('period.monthClose')} ✓ ${p.fiscal_year}-P${p.period_no} ${t('periods.entryNo')} ${entryNo(res)}` : `${t('period.monthClose')} ✓ ${p.fiscal_year}-P${p.period_no}（${t('period.nothing')}）`);
      await refresh();
    } catch (e) {
      await refresh(); // it may have been done all the same
      setError(e instanceof Error ? e.message : t('periods.monthCloseFailed'));
    } finally {
      setBusy(false);
    }
  }

  const years = useMemo(() => [...new Set(periods.map((p) => p.fiscal_year))].sort((a, b) => b - a), [periods]);

  /** Open (create) the twelve periods of a past or future fiscal year. */
  async function handleOpenYear() {
    const y = Number(openYear);
    if (!Number.isInteger(y) || y < 1900) { setError(t('period.openYearBad')); return; }
    setError(''); setOk(''); setBusy(true);
    try {
      const res = await openFiscalYear(companyID, y);
      setOk(res.created > 0 ? `${t('period.openYear')} ${y} ✓ (${res.created})` : `${y}: ${t('period.openYearExists')}`);
      setOpenYear('');
      await refresh();
    } catch (e) {
      await refresh(); // it may have been done all the same
      setError(e instanceof Error ? e.message : t('period.openYear'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content">
        <div className="list-head">
          <h2>{t('period.title')}</h2>
          <span className="muted">{periods.length}</span>
        </div>

        <section className="card list-card">
          <div className="form-row" style={{ marginBottom: 12, alignItems: 'center' }}>
            <select
              value={closeYear ?? currentYear}
              onChange={(e) => setCloseYear(Number(e.target.value))}
              aria-label={t('period.year')}
              style={{ width: 96 }}
            >
              {(years.includes(currentYear) ? years : [currentYear, ...years]).map((y) => (
                <option key={y} value={y}>{y}</option>
              ))}
            </select>
            <button className="primary" onClick={handleYearEnd} disabled={busy}>{t('period.yearEnd')}</button>
            <span className="muted">{t('period.yearEndHint')}</span>
          </div>
          <div className="form-row" style={{ marginBottom: 12, alignItems: 'center' }}>
            <input
              value={openYear}
              onChange={(e) => setOpenYear(e.target.value.replace(/\D/g, '').slice(0, 4))}
              placeholder={String((years[years.length - 1] ?? currentYear) - 1)}
              inputMode="numeric"
              aria-label={t('period.openYear')}
              style={{ width: 96 }}
            />
            <button className="ghost" onClick={handleOpenYear} disabled={busy || !openYear}>{t('period.openYear')}</button>
            <span className="muted">{t('period.openYearHint')}</span>
          </div>
          <table className="report">
            <thead>
              <tr>
                <th>{t('period.year')}</th>
                <th>{t('period.no')}</th>
                <th>{t('period.start')}</th>
                <th>{t('period.end')}</th>
                <th>{t('period.status')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {periods.length === 0 && (
                <tr><td colSpan={6} className="muted">{t('period.empty')}</td></tr>
              )}
              {years.map((y) => (
                <Fragment key={y}>
                  {periods.filter((p) => p.fiscal_year === y).map((p) => (
                    <tr key={p.id}>
                      <td>{p.fiscal_year}</td>
                      <td>{p.period_no}</td>
                      <td>{p.start_date}</td>
                      <td>{p.end_date}</td>
                      <td><span className={`badge badge-${p.status}`}>{t(`period.status.${p.status}`)}</span></td>
                      <td>
                        {p.status === 'open' && (
                          <button className="ghost primary" onClick={() => handleMonthClose(p)} disabled={busy}>
                            {t('period.monthClose')}
                          </button>
                        )}
                        {(() => {
                          const k = advanceKey(p.status);
                          return k ? (
                            <button className="ghost" onClick={() => handleAdvance(p)} disabled={busy}>
                              {t(k)}
                            </button>
                          ) : null;
                        })()}
                      </td>
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </section>

        <div className="admin-msgs">
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </div>
      </main>
    </div>
  );
}
