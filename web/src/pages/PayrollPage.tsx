import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  addPayRunEmployee,
  createEmployee,
  createPayRun,
  deletePayRun,
  getEmployee,
  getPayRun,
  getPayrollSettings,
  listEmployees,
  listPayRuns,
  payRunAction,
  removePayLine,
  setYTDOpening,
  updateEmployee,
  updatePayLine,
  updatePayrollSettings,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import type { Employee, PayLine, PayRun, PayrollSettings, YTDOpening } from '../lib/types';
import { confirm } from '../ui';
import { useUrlTab } from '../lib/urlTab';
import { useCreateIntent } from '../lib/createIntent';

const PROVINCES = ['AB', 'BC', 'MB', 'NB', 'NL', 'NS', 'NT', 'NU', 'ON', 'PE', 'SK', 'YT'];
const FREQUENCIES = [52, 26, 24, 12];

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));
const errText = (e: unknown) => (e instanceof Error ? e.message : String(e));

type Tab = 'runs' | 'employees' | 'settings';

/**
 * Payroll: pay runs (create → adjust → finalize, which posts to the GL),
 * employees, and the GL account mapping. Admin-only on the server.
 */
export default function PayrollPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [tab, setTab] = useUrlTab<Tab>(['runs', 'employees', 'settings'], 'runs');
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');

  const say = { error: (e: unknown) => { setOk(''); setError(errText(e)); }, ok: (m: string) => { setError(''); setOk(m); } };

  return (
    <div className="page">
      <main className="content">
        <section className="card list-card">
          <div className="list-head">
            <h2>{t('nav.payroll')}</h2>
            <div className="scope-tabs" role="tablist">
              {(['runs', 'employees', 'settings'] as Tab[]).map((k) => (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={tab === k}
                  className={tab === k ? 'pill active' : 'pill'}
                  onClick={() => { setTab(k); setError(''); setOk(''); }}
                >
                  {t(`payroll.tab.${k}` as any)}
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
        {tab === 'settings' && <SettingsTab companyID={companyID} say={say} />}
      </main>
    </div>
  );
}

interface Say {
  error: (e: unknown) => void;
  ok: (m: string) => void;
}

// ── Pay runs ────────────────────────────────────────────────────────────────

function RunsTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [runs, setRuns] = useState<PayRun[]>([]);
  const [open, setOpen] = useState<PayRun | null>(null);
  const [busy, setBusy] = useState(false);

  const [freq, setFreq] = useState(26);
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');
  const [payDate, setPayDate] = useState(todayStr());
  const [memo, setMemo] = useState('');

  async function refresh() {
    try {
      setRuns(await listPayRuns(companyID));
    } catch (e) {
      say.error(e);
    }
  }
  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  async function act(fn: () => Promise<PayRun | void>, msg = '') {
    setBusy(true);
    try {
      const r = await fn();
      if (r) setOpen(r);
      if (msg) say.ok(msg);
      await refresh();
    } catch (e) {
      say.error(e);
    } finally {
      setBusy(false);
    }
  }

  function handleCreate(e: FormEvent) {
    e.preventDefault();
    act(() => createPayRun(companyID, { pay_frequency: freq, period_start: start, period_end: end, pay_date: payDate, memo }));
  }

  return (
    <>
      <section className="card" data-create="pay_run">
        <h2>{t('payroll.newRun')}</h2>
        <form onSubmit={handleCreate}>
          <div className="form-row">
            <label>
              {t('payroll.frequency')}
              <select value={freq} onChange={(e) => setFreq(Number(e.target.value))}>
                {FREQUENCIES.map((f) => <option key={f} value={f}>{t(`payroll.freq.${f}` as any)}</option>)}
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
          <button className="primary" type="submit" disabled={busy}>{t('payroll.create')}</button>
        </form>
      </section>

      {open && (
        <RunDetail
          companyID={companyID}
          run={open}
          busy={busy}
          act={act}
          onClose={() => setOpen(null)}
          onDeleted={() => { setOpen(null); refresh(); }}
          say={say}
        />
      )}

      <section className="card list-card">
        <h2>{t('payroll.runs')}</h2>
        <table className="report">
          <thead>
            <tr>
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
              <tr><td colSpan={8} className="muted">{t('payroll.noRuns')}</td></tr>
            )}
            {runs.map((r) => (
              <tr key={r.id}>
                <td>
                  <button className="link" type="button" onClick={() => act(() => getPayRun(companyID, r.id))}>
                    {r.pay_date}
                  </button>
                </td>
                <td>{r.period_start} – {r.period_end}</td>
                <td>{t(`payroll.freq.${r.pay_frequency}` as any)}</td>
                <td className="num">{r.totals.employees}</td>
                <td className="num">{fmt(r.totals.gross)}</td>
                <td className="num">{fmt(r.totals.net)}</td>
                <td className="num">{fmt(r.totals.remittance)}</td>
                <td><StatusTag status={r.status} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

function StatusTag({ status }: { status: PayRun['status'] }) {
  const { t } = useLang();
  return (
    <span className={status === 'finalized' ? 'badge-ok' : 'badge-muted'}>
      {t(`payroll.status.${status}` as any)}
    </span>
  );
}

function RunDetail({
  companyID,
  run,
  busy,
  act,
  onClose,
  onDeleted,
  say,
}: {
  companyID: string;
  run: PayRun;
  busy: boolean;
  act: (fn: () => Promise<PayRun | void>, msg?: string) => Promise<void>;
  onClose: () => void;
  onDeleted: () => void;
  say: Say;
}) {
  const { t } = useLang();
  const draft = run.status === 'draft';
  const lines = run.lines ?? [];
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [addID, setAddID] = useState('');

  useEffect(() => {
    if (draft) listEmployees(companyID).then(setEmployees).catch(say.error);
  }, [companyID, draft, run.id]);

  // Employees on this run's frequency who are not in it yet.
  const addable = useMemo(
    () => employees.filter((e) => e.status === 'active' && e.pay_frequency === run.pay_frequency
      && !lines.some((l) => l.employee_id === e.id)),
    [employees, lines, run.pay_frequency],
  );

  const sum = (f: (l: PayLine) => string) => fmtUnits(lines.reduce((a, l) => a + toUnits(f(l)), 0n));
  const employer = (l: PayLine) => fmtUnits(toUnits(l.employer_cpp) + toUnits(l.employer_cpp2) + toUnits(l.employer_ei));

  function edit(l: PayLine, field: 'hours' | 'gross', value: string) {
    const cur = field === 'hours' ? l.hours : l.gross;
    if (toUnits(value) === toUnits(cur)) return;
    act(() => updatePayLine(companyID, run.id, l.id, { [field]: value.replace(/,/g, '') }));
  }

  return (
    <section className="card list-card">
      <div className="list-head">
        <h2>
          {t('payroll.payDate')} {run.pay_date} · {run.period_start} – {run.period_end} · {t(`payroll.freq.${run.pay_frequency}` as any)}
        </h2>
        <StatusTag status={run.status} />
        <button className="ghost" type="button" onClick={onClose}>{t('payroll.close')}</button>
      </div>
      {run.memo && <p className="muted">{run.memo}</p>}
      <table className="report">
        <thead>
          <tr>
            <th>{t('payroll.employee')}</th>
            <th>{t('payroll.province')}</th>
            <th className="num">{t('payroll.hours')}</th>
            <th className="num">{t('payroll.gross')}</th>
            <th className="num">{t('payroll.cpp')}</th>
            <th className="num">{t('payroll.cpp2')}</th>
            <th className="num">{t('payroll.ei')}</th>
            <th className="num">{t('payroll.fedTax')}</th>
            <th className="num">{t('payroll.provTax')}</th>
            <th className="num">{t('payroll.net')}</th>
            <th className="num">{t('payroll.employerCost')}</th>
            {draft && <th />}
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => (
            <tr key={l.id} title={l.edition}>
              <td>{l.employee_no} · {l.employee_name}</td>
              <td>{l.province}</td>
              <td className="num">
                {draft && l.pay_type === 'hourly' ? (
                  <input key={`${l.id}:${l.hours}`} className="w-80 num" defaultValue={l.hours}
                    onBlur={(e) => edit(l, 'hours', e.target.value)} disabled={busy} />
                ) : l.pay_type === 'hourly' ? l.hours : '—'}
              </td>
              <td className="num">
                {draft && l.pay_type === 'salary' ? (
                  <input key={`${l.id}:${l.gross}`} className="w-120 num" defaultValue={l.gross}
                    onBlur={(e) => edit(l, 'gross', e.target.value)} disabled={busy} />
                ) : fmt(l.gross)}
              </td>
              <td className="num">{fmt(l.cpp)}</td>
              <td className="num">{fmt(l.cpp2)}</td>
              <td className="num">{fmt(l.ei)}</td>
              <td className="num">{fmt(l.federal_tax)}</td>
              <td className="num">{fmt(l.provincial_tax)}</td>
              <td className="num"><b>{fmt(l.net)}</b></td>
              <td className="num">{employer(l)}</td>
              {draft && (
                <td>
                  <button className="ghost danger" type="button" disabled={busy}
                    onClick={() => act(() => removePayLine(companyID, run.id, l.id))}>{t('payroll.remove')}</button>
                </td>
              )}
            </tr>
          ))}
          <tr className="report-total">
            <td colSpan={3}>{t('payroll.total')} ({lines.length})</td>
            <td className="num">{sum((l) => l.gross)}</td>
            <td className="num">{sum((l) => l.cpp)}</td>
            <td className="num">{sum((l) => l.cpp2)}</td>
            <td className="num">{sum((l) => l.ei)}</td>
            <td className="num">{sum((l) => l.federal_tax)}</td>
            <td className="num">{sum((l) => l.provincial_tax)}</td>
            <td className="num">{sum((l) => l.net)}</td>
            <td className="num">{fmt(run.totals.employer_cost)}</td>
            {draft && <td />}
          </tr>
        </tbody>
      </table>
      <p className="muted small">
        {t('payroll.remittance')}: <b>{fmt(run.totals.remittance)}</b>
        {lines[0]?.edition && <> · {t('payroll.edition')}: {lines[0].edition}</>}
        {run.gl_entry_id && <> · {t('payroll.glEntry')} ✓</>}
      </p>

      <div className="entry-actions">
        {draft && addable.length > 0 && (
          <>
            <select value={addID} onChange={(e) => setAddID(e.target.value)}>
              <option value="">{t('payroll.addEmployee')}…</option>
              {addable.map((e) => <option key={e.id} value={e.id}>{e.employee_no} · {e.first_name} {e.last_name}</option>)}
            </select>
            <button className="ghost" type="button" disabled={!addID || busy}
              onClick={() => { const id = addID; setAddID(''); act(() => addPayRunEmployee(companyID, run.id, id)); }}>
              + {t('payroll.addEmployee')}
            </button>
          </>
        )}
        <div className="grow" />
        {draft && (
          <>
            <button className="ghost danger" type="button" disabled={busy}
              onClick={async () => {
                if (!(await confirm({ title: t('payroll.deleteConfirm'), confirmLabel: t('payroll.delete'), danger: true }))) return;
                try {
                  await deletePayRun(companyID, run.id);
                  onDeleted();
                } catch (e) {
                  say.error(e);
                }
              }}>{t('payroll.delete')}</button>
            <button className="ghost" type="button" disabled={busy}
              onClick={() => act(() => payRunAction(companyID, run.id, 'calculate'))}>{t('payroll.recalc')}</button>
            <button className="primary" type="button" disabled={busy || lines.length === 0}
              onClick={async () => (await confirm({ title: t('payroll.finalize'), body: t('payroll.finalizeConfirm'), confirmLabel: t('payroll.finalize') }))
                && act(() => payRunAction(companyID, run.id, 'finalize'), t('payroll.status.finalized') + ' ✓')}>
              {t('payroll.finalize')}
            </button>
          </>
        )}
        {!draft && (
          <button className="ghost danger" type="button" disabled={busy}
            onClick={async () => (await confirm({ title: t('payroll.reopen'), body: t('payroll.reopenConfirm'), confirmLabel: t('payroll.reopen'), danger: true }))
              && act(() => payRunAction(companyID, run.id, 'reopen'), t('payroll.reopen') + ' ✓')}>
            {t('payroll.reopen')}
          </button>
        )}
      </div>
    </section>
  );
}

// ── Employees ───────────────────────────────────────────────────────────────

const blankEmployee = (): Partial<Employee> => ({
  employee_no: '', first_name: '', last_name: '', email: '', province: 'ON', pay_frequency: 26,
  pay_type: 'salary', annual_salary: '', hourly_rate: '', default_hours: '', federal_claim: null,
  provincial_claim: null, ontario_dependants: 0, cpp_exempt: false, ei_exempt: false,
  hire_date: todayStr(), termination_date: '',
});

function EmployeesTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [list, setList] = useState<Employee[]>([]);
  const [form, setForm] = useState<Partial<Employee>>(blankEmployee);
  // "＋ New › Add employee": a blank form.
  useCreateIntent(['employee'], () => setForm(blankEmployee()));
  const [busy, setBusy] = useState(false);

  async function refresh() {
    try {
      setList(await listEmployees(companyID));
    } catch (e) {
      say.error(e);
    }
  }
  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  const set = (patch: Partial<Employee>) => setForm((f) => ({ ...f, ...patch }));

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      const body: Partial<Employee> = {
        ...form,
        annual_salary: form.annual_salary || '0',
        hourly_rate: form.hourly_rate || '0',
        default_hours: form.default_hours || '0',
        federal_claim: form.federal_claim === '' ? null : form.federal_claim,
        provincial_claim: form.provincial_claim === '' ? null : form.provincial_claim,
      };
      const saved = form.id
        ? await updateEmployee(companyID, form.id, body)
        : await createEmployee(companyID, body);
      say.ok(t('payroll.saved') + ' ✓');
      setForm(form.id ? await getEmployee(companyID, saved.id) : blankEmployee());
      await refresh();
    } catch (err) {
      say.error(err);
    } finally {
      setBusy(false);
    }
  }

  async function startEdit(id: string) {
    try {
      setForm(await getEmployee(companyID, id));
    } catch (e) {
      say.error(e);
    }
  }

  return (
    <>
      <section className="card" data-create="employee">
        <div className="list-head">
          <h2>{form.id ? t('payroll.editEmployee') : t('payroll.newEmployee')}</h2>
          {form.id && <button className="ghost" type="button" onClick={() => setForm(blankEmployee())}>+ {t('payroll.newEmployee')}</button>}
        </div>
        <form onSubmit={handleSubmit}>
          <div className="form-row">
            <label>{t('payroll.empNo')}<input className="w-90" value={form.employee_no ?? ''} onChange={(e) => set({ employee_no: e.target.value })} required /></label>
            <label>{t('payroll.firstName')}<input value={form.first_name ?? ''} onChange={(e) => set({ first_name: e.target.value })} required /></label>
            <label>{t('payroll.lastName')}<input value={form.last_name ?? ''} onChange={(e) => set({ last_name: e.target.value })} required /></label>
            <label className="grow">{t('payroll.email')}<input type="email" value={form.email ?? ''} onChange={(e) => set({ email: e.target.value })} /></label>
          </div>
          <div className="form-row">
            <label title={t('payroll.quebecNote')}>
              {t('payroll.province')}
              <select value={form.province} onChange={(e) => set({ province: e.target.value })}>
                {PROVINCES.map((p) => <option key={p} value={p}>{p}</option>)}
              </select>
            </label>
            <label>
              {t('payroll.frequency')}
              <select value={form.pay_frequency} onChange={(e) => set({ pay_frequency: Number(e.target.value) })}>
                {FREQUENCIES.map((f) => <option key={f} value={f}>{t(`payroll.freq.${f}` as any)}</option>)}
              </select>
            </label>
            <label>
              {t('payroll.payType')}
              <select value={form.pay_type} onChange={(e) => set({ pay_type: e.target.value as Employee['pay_type'] })}>
                <option value="salary">{t('payroll.salary')}</option>
                <option value="hourly">{t('payroll.hourly')}</option>
              </select>
            </label>
            {form.pay_type === 'salary' ? (
              <label>{t('payroll.annualSalary')}<input className="w-120 num" value={form.annual_salary ?? ''} onChange={(e) => set({ annual_salary: e.target.value })} required /></label>
            ) : (
              <>
                <label>{t('payroll.hourlyRate')}<input className="w-90 num" value={form.hourly_rate ?? ''} onChange={(e) => set({ hourly_rate: e.target.value })} required /></label>
                <label>{t('payroll.defaultHours')}<input className="w-90 num" value={form.default_hours ?? ''} onChange={(e) => set({ default_hours: e.target.value })} /></label>
              </>
            )}
          </div>
          <div className="form-row">
            <label title={t('payroll.claimHint')}>{t('payroll.fedClaim')}<input className="w-120 num" placeholder={t('payroll.claimDefault')} value={form.federal_claim ?? ''} onChange={(e) => set({ federal_claim: e.target.value })} /></label>
            <label title={t('payroll.claimHint')}>{t('payroll.provClaim')}<input className="w-120 num" placeholder={t('payroll.claimDefault')} value={form.provincial_claim ?? ''} onChange={(e) => set({ provincial_claim: e.target.value })} /></label>
            {form.province === 'ON' && (
              <label>{t('payroll.dependants')}<input className="w-60 num" type="number" min={0} value={form.ontario_dependants ?? 0} onChange={(e) => set({ ontario_dependants: Number(e.target.value) })} /></label>
            )}
            <label className="check"><input type="checkbox" checked={!!form.cpp_exempt} onChange={(e) => set({ cpp_exempt: e.target.checked })} /> {t('payroll.cppExempt')}</label>
            <label className="check"><input type="checkbox" checked={!!form.ei_exempt} onChange={(e) => set({ ei_exempt: e.target.checked })} /> {t('payroll.eiExempt')}</label>
          </div>
          <div className="form-row">
            <label>{t('payroll.hireDate')}<input type="date" value={form.hire_date ?? ''} onChange={(e) => set({ hire_date: e.target.value })} required /></label>
            <label>{t('payroll.termDate')}<input type="date" value={form.termination_date ?? ''} onChange={(e) => set({ termination_date: e.target.value })} /></label>
          </div>
          <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
        </form>
        {form.id && <YTDForm companyID={companyID} employee={form as Employee} onSaved={(e) => { setForm(e); say.ok(t('payroll.saved') + ' ✓'); }} say={say} />}
      </section>

      <section className="card list-card">
        <div className="list-head">
          <h2>{t('payroll.tab.employees')}</h2>
          <span className="muted">{list.length}</span>
        </div>
        <table className="report">
          <thead>
            <tr>
              <th>{t('payroll.empNo')}</th>
              <th>{t('payroll.employee')}</th>
              <th>{t('payroll.province')}</th>
              <th>{t('payroll.frequency')}</th>
              <th>{t('payroll.payType')}</th>
              <th className="num">{t('payroll.annualSalary')} / {t('payroll.hourlyRate')}</th>
              <th>{t('payroll.hireDate')}</th>
              <th>{t('payroll.status')}</th>
            </tr>
          </thead>
          <tbody>
            {list.length === 0 && <tr><td colSpan={8} className="muted">{t('payroll.noEmployees')}</td></tr>}
            {list.map((e) => (
              <tr key={e.id}>
                <td>{e.employee_no}</td>
                <td><button className="link" type="button" onClick={() => startEdit(e.id)}>{e.first_name} {e.last_name}</button></td>
                <td>{e.province}</td>
                <td>{t(`payroll.freq.${e.pay_frequency}` as any)}</td>
                <td>{e.pay_type === 'salary' ? t('payroll.salary') : t('payroll.hourly')}</td>
                <td className="num">{e.pay_type === 'salary' ? fmt(e.annual_salary) : fmt(e.hourly_rate)}</td>
                <td>{e.hire_date}</td>
                <td>
                  <span className={e.status === 'active' ? 'badge-ok' : 'badge-muted'}>
                    {e.status === 'active' ? t('payroll.active') : t('payroll.terminated')}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

const YTD_FIELDS: { key: keyof YTDOpening; label: string }[] = [
  { key: 'gross', label: 'payroll.gross' },
  { key: 'pensionable', label: 'payroll.pensionable' },
  { key: 'insurable', label: 'payroll.insurable' },
  { key: 'cpp', label: 'payroll.cpp' },
  { key: 'cpp2', label: 'payroll.cpp2' },
  { key: 'ei', label: 'payroll.ei' },
  { key: 'federal_tax', label: 'payroll.fedTax' },
  { key: 'provincial_tax', label: 'payroll.provTax' },
];

function YTDForm({ companyID, employee, onSaved, say }: {
  companyID: string;
  employee: Employee;
  onSaved: (e: Employee) => void;
  say: Say;
}) {
  const { t } = useLang();
  const year = Number(todayStr().slice(0, 4));
  const blank = (y: number): YTDOpening =>
    employee.ytd_openings?.find((o) => o.tax_year === y)
    ?? { tax_year: y, gross: '0', pensionable: '0', insurable: '0', cpp: '0', cpp2: '0', ei: '0', federal_tax: '0', provincial_tax: '0' };
  const [ytd, setYtd] = useState<YTDOpening>(() => blank(year));

  useEffect(() => {
    setYtd(blank(ytd.tax_year));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [employee.id, employee.ytd_openings]);

  async function save(e: FormEvent) {
    e.preventDefault();
    try {
      onSaved(await setYTDOpening(companyID, employee.id, ytd));
    } catch (err) {
      say.error(err);
    }
  }

  return (
    <form onSubmit={save} style={{ marginTop: 24, borderTop: '1px solid var(--border)', paddingTop: 12 }}>
      <h3>{t('payroll.ytdTitle')}</h3>
      <p className="muted small">{t('payroll.ytdHint')}</p>
      <div className="form-row">
        <label>
          {t('payroll.taxYear')}
          <input className="w-80 num" type="number" value={ytd.tax_year}
            onChange={(e) => setYtd(blank(Number(e.target.value)))} />
        </label>
        {YTD_FIELDS.map((f) => (
          <label key={f.key}>
            {t(f.label as any)}
            <input className="w-90 num" value={String(ytd[f.key])}
              onChange={(e) => setYtd({ ...ytd, [f.key]: e.target.value })} />
          </label>
        ))}
      </div>
      <button className="ghost primary" type="submit">{t('payroll.saveYtd')}</button>
    </form>
  );
}

// ── Settings ────────────────────────────────────────────────────────────────

function SettingsTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [s, setS] = useState<PayrollSettings | null>(null);

  useEffect(() => {
    getPayrollSettings(companyID).then(setS).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  if (!s) return null;
  const fields: { key: keyof PayrollSettings; label: string }[] = [
    { key: 'wages_expense_account', label: 'payroll.wagesAcct' },
    { key: 'employer_expense_account', label: 'payroll.employerAcct' },
    { key: 'remittance_payable_account', label: 'payroll.remitAcct' },
    { key: 'net_pay_payable_account', label: 'payroll.netAcct' },
  ];

  async function save(e: FormEvent) {
    e.preventDefault();
    try {
      setS(await updatePayrollSettings(companyID, s!));
      say.ok(t('payroll.saved') + ' ✓');
    } catch (err) {
      say.error(err);
    }
  }

  return (
    <section className="card">
      <h2>{t('payroll.tab.settings')}</h2>
      <p className="muted small">{t('payroll.settingsHint')}</p>
      <form onSubmit={save}>
        <div className="form-row">
          {fields.map((f) => (
            <label key={f.key}>
              {t(f.label as any)}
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
