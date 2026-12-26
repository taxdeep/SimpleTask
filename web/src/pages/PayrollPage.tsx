import { FormEvent, useEffect, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import EmployeesTab, { type Say } from '../components/payroll/EmployeesTab';
import FilingDetails from '../components/payroll/FilingDetails';
import RemittancesTab from '../components/payroll/RemittancesTab';
import ROETab from '../components/payroll/ROETab';
import T4Tab from '../components/payroll/T4Tab';
import RunWizard, { type Step } from '../components/payroll/RunWizard';
import { createPayRun, getPayrollSettings, listPayRuns, RequestError, updatePayrollSettings } from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { differs, newTab, useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, toUnits } from '../lib/money';
import { FREQUENCIES, nextPeriod } from '../lib/payroll';
import type { DeductionType, EarningType, PayRun, PayrollSettings } from '../lib/types';
import { useUrlTab } from '../lib/urlTab';
import { MessageBar } from '../ui';

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));
const errText = (e: unknown) => (e instanceof Error ? e.message : String(e));

const TABS = ['runs', 'employees', 'remit', 't4', 'roe', 'settings'] as const;
type Tab = (typeof TABS)[number];

/**
 * Payroll: pay runs (enter → review → pay → finalize, which posts to the GL),
 * employees, CRA remittances, T4s, records of employment, and settings.
 * Admin-only on the server. An open
 * run is in the URL: ?run=<id>&step=<step>.
 */
export default function PayrollPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [tab, setTab] = useUrlTab<Tab>(TABS, 'runs');
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');

  const say = { error: (e: unknown) => { setOk(''); setError(errText(e)); }, ok: (m: string) => { setError(''); setOk(m); } };

  const go = (k: Tab) => { setTab(k, { run: '', step: '', year: '', roe: '', view: '' }); setError(''); setOk(''); };
  const settings = () => go('settings');

  return (
    <div className="page">
      <main className="content">
        <section className="card list-card no-print">
          <div className="list-head">
            <h2>{t('nav.payroll')}</h2>
            <div className="scope-tabs" role="tablist">
              {TABS.map((k) => (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={tab === k}
                  className={tab === k ? 'pill active' : 'pill'}
                  onClick={() => go(k)}
                >
                  {t(`payroll.tab.${k}` as TKey)}
                </button>
              ))}
            </div>
          </div>
          <p className="muted small">{t('payroll.disclaimer')} {t('payroll.adminOnly')}</p>
          <div className="admin-msgs">
            {error && <div className="error">{error}</div>}
            {ok && <div className="ok">{ok}</div>}
          </div>
        </section>

        {tab === 'runs' && <RunsTab companyID={companyID} say={say} />}
        {tab === 'employees' && <EmployeesTab companyID={companyID} say={say} />}
        {tab === 'remit' && <RemittancesTab companyID={companyID} say={say} onSettings={settings} />}
        {tab === 't4' && <T4Tab companyID={companyID} say={say} onSettings={settings} />}
        {tab === 'roe' && <ROETab companyID={companyID} say={say} />}
        {tab === 'settings' && <><FilingDetails companyID={companyID} say={say} /><SettingsTab companyID={companyID} say={say} /></>}
      </main>
    </div>
  );
}

// ── Pay runs ────────────────────────────────────────────────────────────────

function RunsTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [params, setParams] = useSearchParams();
  const runID = params.get('run') ?? '';
  const [runs, setRuns] = useState<PayRun[]>([]);
  const [types, setTypes] = useState<EarningType[]>([]);
  const [deductionTypes, setDeductionTypes] = useState<DeductionType[]>([]);
  const [busy, setBusy] = useState(false);

  const [type, setType] = useState<PayRun['run_type']>('regular');
  const [freq, setFreq] = useState(0);
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');
  const [payDate, setPayDate] = useState(todayStr());
  const [memo, setMemo] = useState('');
  /** The run that already covers the period asked for. */
  const [taken, setTaken] = useState<PayRun | null>(null);
  useEffect(() => setTaken(null), [type, freq, start, end]);

  /** Offer the period after the last run of this frequency. */
  function suggest(list: PayRun[], f: number) {
    setFreq(f);
    const n = nextPeriod(list, f);
    if (n) { setStart(n.start); setEnd(n.end); setPayDate(n.pay); }
  }
  async function refresh(first = false): Promise<PayRun[] | undefined> {
    try {
      const list = await listPayRuns(companyID);
      setRuns(list);
      if (first) suggest(list, list[0]?.pay_frequency ?? 26);
      return list;
    } catch (e) {
      say.error(e);
    }
  }
  useEffect(() => {
    refresh(true);
    getPayrollSettings(companyID).then((s) => { setTypes(s.earning_types); setDeductionTypes(s.deduction_types); }).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  /** Opening or closing a run is a history step, so Back returns to the list; moving between steps is not. */
  function show(run: string, step: Step | '', replace = false) {
    setParams((prev) => {
      const q = new URLSearchParams(prev);
      if (run) q.set('run', run); else q.delete('run');
      if (step) q.set('step', step); else q.delete('step');
      return q;
    }, { replace });
  }

  async function create(overlap = false) {
    setBusy(true);
    setTaken(null);
    try {
      const r = await createPayRun(companyID, { run_type: type, pay_frequency: freq, period_start: start, period_end: end, pay_date: payDate, memo, allow_overlap: overlap });
      setMemo('');
      say.ok('');
      show(r.id, 'entry');
      await refresh();
    } catch (err) {
      const other = err instanceof RequestError && err.code === 'payroll.run.period_exists'
        ? (await refresh())?.find((r) => r.id === err.ref) : undefined;
      if (other) {
        say.ok('');
        setTaken(other);
      } else say.error(err);
    } finally {
      setBusy(false);
    }
  }

  if (runID) {
    return types.length > 0 ? (
      <RunWizard
        key={runID} companyID={companyID} runID={runID} runs={runs} types={types} deductionTypes={deductionTypes}
        step={(params.get('step') ?? '') as Step | ''} setStep={(s) => show(runID, s, true)}
        onClose={() => show('', '')} onChanged={() => refresh()} onError={say.error} clearMsgs={() => say.ok('')}
      />
    ) : null;
  }
  return (
    <>
      <section className="card" data-create="pay_run">
        <h2>{t('payroll.newRun')}</h2>
        <form onSubmit={(e: FormEvent) => { e.preventDefault(); create(); }}>
          <div className="form-row">
            <label>
              {t('payroll.runType')}
              <select value={type} onChange={(e) => setType(e.target.value as PayRun['run_type'])}>
                <option value="regular">{t('payroll.regularRun')}</option>
                <option value="off_cycle">{t('payroll.offCycle')}</option>
              </select>
            </label>
            <label>
              {t('payroll.frequency')}
              <select value={freq} onChange={(e) => suggest(runs, Number(e.target.value))}>
                {FREQUENCIES.map((f) => <option key={f} value={f}>{t(`payroll.freq.${f}` as TKey)}</option>)}
              </select>
            </label>
            <label>
              {t('payroll.periodStart')}
              <input type="date" value={start} onChange={(e) => setStart(e.target.value)} required />
            </label>
            <label>
              {t('payroll.periodEnd')}
              <input type="date" value={end} onChange={(e) => setEnd(e.target.value)} required />
            </label>
            <label>
              {t('payroll.payDate')}
              <input type="date" value={payDate} onChange={(e) => setPayDate(e.target.value)} required />
            </label>
            <label className="grow">
              {t('payroll.memo')}
              <input value={memo} onChange={(e) => setMemo(e.target.value)} />
            </label>
          </div>
          {type === 'off_cycle' && <p className="muted small">{t('payroll.offCycleHint')}</p>}
          {taken && (
            <div className="notice-gap"><MessageBar tone="warning" action={{ label: t('payroll.openExisting'), onClick: () => show(taken.id, '') }}>
              <b>{t('payroll.existsTitle')}</b><br />
              {t('payroll.existsBody').replace('{no}', taken.run_no && `${taken.run_no} · `).replace('{period}', `${taken.period_start} – ${taken.period_end}`)
                .replace('{pay}', taken.pay_date).replace('{status}', t(`payroll.status.${taken.status}` as TKey))}
            </MessageBar></div>
          )}
          {taken
            ? <button className="ghost danger" type="button" disabled={busy} onClick={() => create(true)}>{t('payroll.createAnyway')}</button>
            : <button className="primary" type="submit" disabled={busy || !freq}>{t('payroll.create')}</button>}
        </form>
      </section>

      <section className="card list-card">
        <h2>{t('payroll.runs')}</h2>
        <table className="report">
          <thead>
            <tr>
              <th>{t('payroll.runNo')}</th>
              <th>{t('payroll.payDate')}</th>
              <th>{t('payroll.period')}</th>
              <th>{t('payroll.frequency')}</th>
              <th className="num">{t('payroll.employees')}</th>
              <th className="num">{t('payroll.gross')}</th>
              <th className="num">{t('payroll.net')}</th>
              <th className="num">{t('payroll.remittance')}</th>
              <th>{t('payroll.status')}</th>
            </tr>
          </thead>
          <tbody>
            {runs.length === 0 && (
              <tr><td colSpan={9} className="muted">{t('payroll.noRuns')}</td></tr>
            )}
            {runs.map((r) => (
              <tr key={r.id} className={r.status === 'void' ? 'voided' : ''}>
                <td className="nowrap">{r.run_no || '—'}</td>
                <td><button className="link" type="button" onClick={() => { say.ok(''); show(r.id, ''); }}>{r.pay_date}</button></td>
                <td>{r.period_start} – {r.period_end}</td>
                <td>{t(`payroll.freq.${r.pay_frequency}` as TKey)}{r.run_type === 'off_cycle' && ` · ${t('payroll.offCycle')}`}</td>
                <td className="num">{r.totals.employees}</td>
                <td className="num">{fmt(r.totals.gross)}</td>
                <td className="num">{fmt(r.totals.net)}</td>
                <td className="num">{fmt(r.totals.remittance)}</td>
                <td>
                  <span className={r.status === 'finalized' ? 'badge-ok' : 'badge-muted'}>{t(`payroll.status.${r.status}` as TKey)}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

// ── Settings ────────────────────────────────────────────────────────────────

function SettingsTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [s, setS] = useState<PayrollSettings | null>(null);
  const [saved, setSaved] = useState<PayrollSettings | null>(null);
  useLeaveGuard(differs(s, saved), newTab);
  const show = (x: PayrollSettings) => { setS(x); setSaved(x); };

  useEffect(() => {
    getPayrollSettings(companyID).then(show).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  if (!s) return null;
  const fields: { key: keyof PayrollSettings; label: string }[] = [
    { key: 'wages_expense_account', label: 'payroll.wagesAcct' },
    { key: 'employer_expense_account', label: 'payroll.employerAcct' },
    { key: 'remittance_payable_account', label: 'payroll.remitAcct' },
    { key: 'net_pay_payable_account', label: 'payroll.netAcct' },
    { key: 'tips_payable_account', label: 'payroll.tipsAcct' },
    { key: 'reimbursement_account', label: 'payroll.reimbAcct' },
    { key: 'vacation_expense_account', label: 'payroll.vacExpAcct' },
    { key: 'vacation_payable_account', label: 'payroll.vacPayAcct' },
    { key: 'deductions_payable_account', label: 'payroll.dedAcct' },
    { key: 'advances_account', label: 'payroll.advAcct' },
  ];

  async function save(e: FormEvent) {
    e.preventDefault();
    try {
      show(await updatePayrollSettings(companyID, s!));
      say.ok(t('payroll.saved') + ' ✓');
    } catch (err) {
      say.error(err);
    }
  }

  return (
    <section className="card">
      <h2>{t('payroll.acctTitle')}</h2>
      <p className="muted small">{t('payroll.settingsHint')}</p>
      <form onSubmit={save}>
        <div className="form-row">
          {fields.map((f) => (
            <label key={f.key}>
              {t(f.label as TKey)}
              <input className="w-90" value={String(s[f.key])} onChange={(e) => setS({ ...s, [f.key]: e.target.value })} required />
            </label>
          ))}
        </div>
        <button className="primary" type="submit">{t('common.save')}</button>
      </form>
      <p className="muted small">{t('payroll.editions')}: {s.editions.join(' · ')}</p>
    </section>
  );
}
