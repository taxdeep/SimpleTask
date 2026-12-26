import { type FormEvent, useEffect, useState } from 'react';
import { Plus, X } from 'lucide-react';
import { createEmployee, getEmployee, getPayrollSettings, listEmployees, revealSIN, setYTDOpening, updateEmployee } from '../../lib/api';
import { useCreateIntent } from '../../lib/createIntent';
import { todayStr } from '../../lib/fiscalYear';
import { useLang, type TKey } from '../../lib/i18n';
import { differs, newTab, useLeaveGuard } from '../../lib/leaveGuard';
import { fmtUnits, toUnits } from '../../lib/money';
import { FREQUENCIES, missingForT4, nextEmployeeNo, PROVINCES, vacationRateLow } from '../../lib/payroll';
import type { DeductionType, Employee, PaymentMethod, RecurringDeduction, VacationMethod, YTDOpening } from '../../lib/types';
import { scrollBehavior } from '../../lib/motion';
import { Badge, DatePicker } from '../../ui';

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));

export interface Say {
  error: (e: unknown) => void;
  ok: (m: string) => void;
}

const blankEmployee = (): Partial<Employee> => ({
  first_name: '', last_name: '', email: '', province: 'ON', pay_frequency: 26,
  pay_type: 'salary', annual_salary: '', hourly_rate: '', default_hours: '', federal_claim: null,
  provincial_claim: null, ontario_dependants: 0, cpp_exempt: false, ei_exempt: false,
  hire_date: todayStr(), termination_date: '', birth_date: '', job_title: '', address_line: '', city: '',
  address_region: '', postal_code: '', dental_code: null, payment_method: 'cheque', sin_last3: '', sin_expiry: '',
  vacation_method: 'none', vacation_rate: '4', vacation_opening: '', auto_overtime: true, deductions: [],
});

export default function EmployeesTab({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [list, setList] = useState<Employee[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [form, setForm] = useState<Partial<Employee>>(blankEmployee);
  /** The form as it was opened. */
  const [clean, setClean] = useState<Partial<Employee>>(blankEmployee);
  useLeaveGuard(differs(form, clean), newTab);
  const start = (f: Partial<Employee>) => { setForm(f); setClean(f); };
  const [sinReady, setSinReady] = useState(true);
  const [dedTypes, setDedTypes] = useState<DeductionType[]>([]);
  // "＋ New › Add employee": a blank form.
  useCreateIntent(['employee'], () => start(blankEmployee()));
  const [busy, setBusy] = useState(false);

  async function refresh() {
    try {
      setList(await listEmployees(companyID));
      setLoaded(true);
    } catch (e) {
      say.error(e);
    }
  }
  useEffect(() => {
    refresh();
    getPayrollSettings(companyID).then((s) => { setSinReady(s.sin_ready); setDedTypes(s.deduction_types); }).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // A new employee is offered the next number until another one is typed.
  const employeeNo = form.employee_no ?? (loaded ? nextEmployeeNo(list.map((x) => x.employee_no)) : '');

  const set = (patch: Partial<Employee>) => setForm((f) => ({ ...f, ...patch }));

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      const body: Partial<Employee> = {
        ...form,
        employee_no: employeeNo,
        annual_salary: form.annual_salary || '0',
        hourly_rate: form.hourly_rate || '0',
        default_hours: form.default_hours || '0',
        vacation_rate: form.vacation_rate || '0',
        vacation_opening: form.vacation_opening || '0',
        deductions: (form.deductions ?? []).map((d) => ({ ...d, amount: d.amount || '0', percent: d.percent || '0', limit_total: d.limit_total || '0' })),
        federal_claim: form.federal_claim === '' ? null : form.federal_claim,
        provincial_claim: form.provincial_claim === '' ? null : form.provincial_claim,
      };
      const saved = form.id
        ? await updateEmployee(companyID, form.id, body)
        : await createEmployee(companyID, body);
      say.ok(t('payroll.saved'));
      start(form.id ? await getEmployee(companyID, saved.id) : blankEmployee());
      await refresh();
    } catch (err) {
      await refresh(); // a new one may be there all the same
      say.error(err);
    } finally {
      setBusy(false);
    }
  }

  async function startEdit(id: string) {
    try {
      start(await getEmployee(companyID, id));
      window.scrollTo({ top: 0, behavior: scrollBehavior() });
    } catch (e) {
      say.error(e);
    }
  }

  return (
    <>
      <section className="card" data-create="employee">
        <div className="list-head">
          <h2>{form.id ? t('payroll.editEmployee') : t('payroll.newEmployee')}</h2>
          {form.id && <button className="ghost" type="button" onClick={() => start(blankEmployee())}>+ {t('payroll.newEmployee')}</button>}
        </div>
        <form onSubmit={handleSubmit} autoComplete="off">
          <div className="form-row">
            <label>{t('payroll.empNo')}<input className="w-90" value={employeeNo} onChange={(e) => set({ employee_no: e.target.value })} required /></label>
            <label>{t('payroll.firstName')}<input value={form.first_name ?? ''} onChange={(e) => set({ first_name: e.target.value })} required /></label>
            <label>{t('payroll.lastName')}<input value={form.last_name ?? ''} onChange={(e) => set({ last_name: e.target.value })} required /></label>
            <label>{t('payroll.jobTitle')}<input value={form.job_title ?? ''} onChange={(e) => set({ job_title: e.target.value })} /></label>
            <label className="grow">{t('payroll.email')}<input type="email" value={form.email ?? ''} onChange={(e) => set({ email: e.target.value })} /></label>
          </div>

          <h3 className="pr-group">{t('payroll.group.pay')}</h3>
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
                {FREQUENCIES.map((f) => <option key={f} value={f}>{t(`payroll.freq.${f}` as TKey)}</option>)}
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
            <label>
              {t('payroll.payMethod')}
              <select value={form.payment_method} onChange={(e) => set({ payment_method: e.target.value as PaymentMethod })}>
                {(['cheque', 'transfer', 'cash'] as const).map((m) => <option key={m} value={m}>{t(`payroll.pay.${m}` as TKey)}</option>)}
              </select>
            </label>
            <label>{t('payroll.hireDate')}<DatePicker value={form.hire_date ?? ''} onChange={(v) => set({ hire_date: v })} required ariaLabel={t('payroll.hireDate')} /></label>
            <label>{t('payroll.termDate')}<DatePicker value={form.termination_date ?? ''} onChange={(v) => set({ termination_date: v })} ariaLabel={t('payroll.termDate')} /></label>
          </div>

          <h3 className="pr-group">{t('payroll.group.vacation')}</h3>
          <div className="form-row">
            <label title={t(`payroll.vac.${form.vacation_method}Hint` as TKey)}>
              {t('payroll.vacMethod')}
              <select value={form.vacation_method} onChange={(e) => set({ vacation_method: e.target.value as VacationMethod })}>
                {(['none', 'each_pay', 'accrue'] as const).map((m) => <option key={m} value={m}>{t(`payroll.vac.${m}` as TKey)}</option>)}
              </select>
            </label>
            {form.vacation_method !== 'none' && (
              <label>{t('payroll.vacRate')}<input className="w-60 num" value={form.vacation_rate ?? ''} onChange={(e) => set({ vacation_rate: e.target.value })} required /></label>
            )}
            {(form.vacation_method === 'accrue' || Number(form.vacation_opening) !== 0) && (
              <label title={t('payroll.vacOpeningHint')}>{t('payroll.vacOpening')}<input className="w-120 num" value={form.vacation_opening ?? ''} onChange={(e) => set({ vacation_opening: e.target.value })} /></label>
            )}
            {form.pay_type === 'hourly' && form.province === 'BC' && (
              <label className="check" title={t('payroll.autoOvertimeHint')}><input type="checkbox" checked={!!form.auto_overtime} onChange={(e) => set({ auto_overtime: e.target.checked })} /> {t('payroll.autoOvertime')}</label>
            )}
          </div>
          <p className="muted small">{t(`payroll.vac.${form.vacation_method}Hint` as TKey)}</p>
          {vacationRateLow({ ...(form as Employee), status: 'active' }, todayStr()) && <p className="je-warn">{t('payroll.vacRateLow')}</p>}

          <h3 className="pr-group">{t('payroll.group.deductions')}</h3>
          <RecurringDeductions rows={form.deductions ?? []} types={dedTypes} set={(deductions) => set({ deductions })} />

          <h3 className="pr-group">{t('payroll.group.t4')}</h3>
          <div className="form-row">
            <SINField key={form.id ?? 'new'} companyID={companyID} form={form} set={set} ready={sinReady} say={say} />
            {(form.sin ? form.sin.trim().startsWith('9') : !!form.sin_expiry) && (
              <label>{t('payroll.sinExpiry')}<DatePicker value={form.sin_expiry ?? ''} onChange={(v) => set({ sin_expiry: v })} ariaLabel={t('payroll.sinExpiry')} /></label>
            )}
            <label title={t('payroll.birthHint')}>{t('payroll.birthDate')}<DatePicker value={form.birth_date ?? ''} onChange={(v) => set({ birth_date: v })} ariaLabel={t('payroll.birthDate')} /></label>
            <label title={t('payroll.dentalHint')}>
              {t('payroll.dental')}
              <select value={form.dental_code ?? ''} onChange={(e) => set({ dental_code: e.target.value ? Number(e.target.value) : null })}>
                <option value="">—</option>
                {[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>{t(`payroll.dental.${n}` as TKey)}</option>)}
              </select>
            </label>
          </div>
          <div className="form-row">
            <label className="grow">{t('payroll.address')}<input value={form.address_line ?? ''} onChange={(e) => set({ address_line: e.target.value })} /></label>
            <label>{t('payroll.city')}<input value={form.city ?? ''} onChange={(e) => set({ city: e.target.value })} /></label>
            <label>{t('payroll.region')}<input className="w-60" maxLength={2} value={form.address_region ?? ''} onChange={(e) => set({ address_region: e.target.value.toUpperCase() })} /></label>
            <label>{t('payroll.postal')}<input className="w-90" value={form.postal_code ?? ''} onChange={(e) => set({ postal_code: e.target.value.toUpperCase() })} /></label>
          </div>

          <h3 className="pr-group">{t('payroll.group.tax')}</h3>
          <div className="form-row">
            <label title={t('payroll.claimHint')}>{t('payroll.fedClaim')}<input className="w-120 num" placeholder={t('payroll.claimDefault')} value={form.federal_claim ?? ''} onChange={(e) => set({ federal_claim: e.target.value })} /></label>
            <label title={t('payroll.claimHint')}>{t('payroll.provClaim')}<input className="w-120 num" placeholder={t('payroll.claimDefault')} value={form.provincial_claim ?? ''} onChange={(e) => set({ provincial_claim: e.target.value })} /></label>
            {form.province === 'ON' && (
              <label>{t('payroll.dependants')}<input className="w-60 num" type="number" min={0} value={form.ontario_dependants ?? 0} onChange={(e) => set({ ontario_dependants: Number(e.target.value) })} /></label>
            )}
            <label className="check"><input type="checkbox" checked={!!form.cpp_exempt} onChange={(e) => set({ cpp_exempt: e.target.checked })} /> {t('payroll.cppExempt')}</label>
            <label className="check"><input type="checkbox" checked={!!form.ei_exempt} onChange={(e) => set({ ei_exempt: e.target.checked })} /> {t('payroll.eiExempt')}</label>
          </div>
          <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
        </form>
        {form.id && <YTDForm companyID={companyID} employee={form as Employee} onSaved={(e) => { start(e); say.ok(t('payroll.saved')); }} say={say} />}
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
              <th>{t('payroll.t4Info')}</th>
              <th>{t('payroll.status')}</th>
            </tr>
          </thead>
          <tbody>
            {list.length === 0 && <tr><td colSpan={9} className="muted">{t('payroll.noEmployees')}</td></tr>}
            {list.map((e) => {
              const missing = missingForT4(e);
              const expired = !!e.sin_expiry && e.sin_expiry < todayStr();
              return (
                <tr key={e.id}>
                  <td>{e.employee_no}</td>
                  <td><button className="link" type="button" onClick={() => startEdit(e.id)}>{e.first_name} {e.last_name}</button></td>
                  <td>{e.province}</td>
                  <td>{t(`payroll.freq.${e.pay_frequency}` as TKey)}</td>
                  <td>{e.pay_type === 'salary' ? t('payroll.salary') : t('payroll.hourly')}</td>
                  <td className="num">{e.pay_type === 'salary' ? fmt(e.annual_salary) : fmt(e.hourly_rate)}</td>
                  <td>{e.hire_date}{vacationRateLow(e, todayStr()) && <> <Badge tone="warning" title={t('payroll.vacRateLow')}>{t('payroll.vacRateLowShort')}</Badge></>}</td>
                  <td>
                    {missing.map((m) => <Badge key={m} tone="warning">{t(`payroll.missing.${m}` as TKey)}</Badge>)}
                    {expired && <Badge tone="warning">{t('payroll.sinExpired')}</Badge>}
                    {missing.length === 0 && !expired && '✓'}
                  </td>
                  <td>
                    <Badge tone={e.status === 'active' ? 'success' : 'neutral'}>
                      {e.status === 'active' ? t('payroll.active') : t('payroll.terminated')}
                    </Badge>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>
    </>
  );
}

/** What comes off every regular pay besides CPP, EI and tax. */
function RecurringDeductions({ rows, types, set }: { rows: RecurringDeduction[]; types: DeductionType[]; set: (x: RecurringDeduction[]) => void }) {
  const { t } = useLang();
  const patch = (i: number, x: Partial<RecurringDeduction>) => set(rows.map((r, k) => (k === i ? { ...r, ...x } : r)));
  const isPercent = (r: RecurringDeduction) => r.percent !== '' && Number(r.percent) !== 0 || r.amount === '';
  const text = (s: string) => (s !== '' && Number(s) === 0 ? '' : s);
  return (
    <div className="pr-recurring">
      {rows.length > 0 && (
        <table className="report">
          <thead><tr>
            <th>{t('payroll.dedType')}</th><th>{t('payroll.dedBasis')}</th><th className="num">{t('payroll.dedPerPay')}</th>
            <th className="num" title={t('payroll.dedLimitHint')}>{t('payroll.dedLimit')}</th><th className="num">{t('payroll.dedTaken')}</th><th>{t('payroll.memo')}</th><th />
          </tr></thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={r.id ?? `new${i}`}>
                <td><select value={r.type} aria-label={t('payroll.dedType')} onChange={(e) => patch(i, { type: e.target.value })}>
                  {types.map((x) => <option key={x.code} value={x.code}>{t(`payroll.dt.${x.code}` as TKey)}</option>)}
                </select></td>
                <td><select value={isPercent(r) ? 'percent' : 'amount'} aria-label={t('payroll.dedBasis')}
                  onChange={(e) => patch(i, e.target.value === 'percent' ? { percent: '', amount: '' } : { percent: '0', amount: '0' })}>
                  <option value="amount">{t('payroll.dedFixed')}</option><option value="percent">{t('payroll.dedPercent')}</option>
                </select></td>
                <td className="num"><input className="w-90 num" inputMode="decimal" required aria-label={t('payroll.dedPerPay')}
                  value={isPercent(r) ? r.percent : text(r.amount)}
                  onChange={(e) => patch(i, isPercent(r) ? { percent: e.target.value, amount: '' } : { amount: e.target.value || '0', percent: '0' })} />{isPercent(r) && ' %'}</td>
                <td className="num"><input className="w-90 num" inputMode="decimal" aria-label={t('payroll.dedLimit')} placeholder={t('payroll.dedNoLimit')}
                  value={text(r.limit_total)} onChange={(e) => patch(i, { limit_total: e.target.value })} /></td>
                <td className="num muted">{fmt(r.taken ?? '0')}</td>
                <td><input value={r.memo} maxLength={200} aria-label={t('payroll.memo')} onChange={(e) => patch(i, { memo: e.target.value })} /></td>
                <td><button className="ghost" type="button" title={t('payroll.removeDed')} aria-label={t('payroll.removeDed')} onClick={() => set(rows.filter((_, k) => k !== i))}><X size={14} /></button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <button className="ghost act" type="button" disabled={!types.length}
        onClick={() => set([...rows, { type: types[0].code, amount: '0', percent: '0', limit_total: '0', memo: '' }])}><Plus size={14} /> {t('payroll.addDed')}</button>
      {rows.length > 0 && <p className="muted small">{t('payroll.dedRecurringHint')}</p>}
    </div>
  );
}

/** The SIN: only its last three digits, until asked for (which is recorded) or replaced. */
function SINField({ companyID, form, set, ready, say }: {
  companyID: string;
  form: Partial<Employee>;
  set: (p: Partial<Employee>) => void;
  ready: boolean;
  say: Say;
}) {
  const { t } = useLang();
  const [shown, setShown] = useState('');
  const [replacing, setReplacing] = useState(false);
  // A revealed SIN hides itself again.
  useEffect(() => {
    if (!shown) return;
    const id = window.setTimeout(() => setShown(''), 30_000);
    return () => window.clearTimeout(id);
  }, [shown]);
  // Saved: back to the masked number.
  useEffect(() => { setReplacing(false); setShown(''); }, [form.version]);

  if (form.sin_last3 && !replacing) {
    return (
      <div className="pr-sin">
        <span className="muted small">{t('payroll.sin')}</span>
        <div>
          <code>{shown ? shown.replace(/(\d{3})(?=\d)/g, '$1 ') : `••• ••• ${form.sin_last3}`}</code>
          <button className="link" type="button" onClick={async () => {
            if (shown) { setShown(''); return; }
            try { setShown(await revealSIN(companyID, form.id!)); } catch (e) { say.error(e); }
          }}>{shown ? t('payroll.sinHide') : t('payroll.sinShow')}</button>
          <button className="link" type="button" onClick={() => setReplacing(true)}>{t('payroll.sinReplace')}</button>
        </div>
      </div>
    );
  }
  return (
    <label title={ready ? t('payroll.sinHint') : t('payroll.sinNoKey')}>
      {t('payroll.sin')}
      <input className="w-120" inputMode="numeric" autoComplete="off" maxLength={11} disabled={!ready}
        placeholder={ready ? '000 000 000' : t('payroll.sinNoKeyShort')}
        value={form.sin ?? ''} onChange={(e) => set({ sin: e.target.value })} />
    </label>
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
  useLeaveGuard(differs(ytd, blank(ytd.tax_year)), newTab);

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
    <form onSubmit={save} className="pr-ytd">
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
            {t(f.label as TKey)}
            <input className="w-90 num" value={String(ytd[f.key])}
              onChange={(e) => setYtd({ ...ytd, [f.key]: e.target.value })} />
          </label>
        ))}
      </div>
      <button className="ghost primary" type="submit">{t('payroll.saveYtd')}</button>
    </form>
  );
}
