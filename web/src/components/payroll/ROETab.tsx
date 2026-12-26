import { FormEvent, useEffect, useState } from 'react';
import { ArrowLeft, Download, Plus, Printer, X } from 'lucide-react';
import { useSearchParams } from 'react-router-dom';
import { amendROE, createROE, deleteROE, downloadROE, getROE, listEmployees, listROEs, saveROE } from '../../lib/api';
import { useLang, type TKey } from '../../lib/i18n';
import { newTab, useLeaveGuard } from '../../lib/leaveGuard';
import { fmtUnits, toUnits } from '../../lib/money';
import type { Employee, ROE, ROEAmount, ROEPeriod, ROESummary } from '../../lib/types';
import type { Say } from './EmployeesTab';
import { fmt, IssueList, text } from './filing';
import { Badge, confirm, DatePicker } from '../../ui';

const REASONS = ['A00', 'A01', 'B00', 'D00', 'E00', 'E02', 'E03', 'E04', 'E05', 'E06', 'E09', 'E10', 'E11', 'F00', 'G00', 'G07', 'H00', 'J00',
  'K00', 'K12', 'K13', 'K14', 'K15', 'K16', 'K17', 'M00', 'M08', 'N00', 'P00', 'Z00'];
const MONIES = ['B05', 'B06', 'B07', 'B08', 'B09', 'B10', 'B11', 'E00', 'G00', 'H00', 'I00', 'J00', 'O00', 'Q00', 'R00', 'S00', 'T00', 'U12', 'U13', 'U14', 'U15', 'Y00'];
const STARTS = ['B05', 'B06', 'B07', 'H00', 'I00', 'O00', 'S00'];
const ENDS = ['B06', 'H00', 'O00', 'S00'];
const PERIODS = ['W', 'B', 'S', 'E', 'M', 'O'];

/** Records of employment: the list, or the open one (?roe=<id>). */
export default function ROETab({ companyID, say }: { companyID: string; say: Say }) {
  const [params, setParams] = useSearchParams();
  const id = params.get('roe') ?? '';
  const show = (next: string) => setParams((p) => { const q = new URLSearchParams(p); if (next) q.set('roe', next); else q.delete('roe'); return q; });
  return id
    ? <Editor key={id} companyID={companyID} id={id} say={say} show={show} />
    : <List companyID={companyID} say={say} show={show} />;
}

function List({ companyID, say, show }: { companyID: string; say: Say; show: (id: string) => void }) {
  const { t } = useLang();
  const [rows, setRows] = useState<ROESummary[] | null>(null);
  const [emps, setEmps] = useState<Employee[]>([]);
  const [emp, setEmp] = useState('');
  const [lastDay, setLastDay] = useState('');
  const [periodEnd, setPeriodEnd] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    listROEs(companyID).then(setRows).catch(say.error);
    listEmployees(companyID).then(setEmps).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  async function create(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      const x = await createROE(companyID, { employee_id: emp, last_day: lastDay, period_end: periodEnd, period_type: '' });
      say.ok('');
      show(x.id);
    } catch (err) {
      say.error(err);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <section className="card">
        <h2>{t('roe.new')}</h2>
        <form onSubmit={create}>
          <div className="form-row">
            <label className="grow">{t('payroll.employee')}
              <select value={emp} required onChange={(e) => { setEmp(e.target.value); setLastDay(emps.find((x) => x.id === e.target.value)?.termination_date ?? ''); }}>
                <option value="" disabled>{t('roe.pick')}</option>
                {emps.map((x) => <option key={x.id} value={x.id}>{x.employee_no} · {x.first_name} {x.last_name}</option>)}
              </select>
            </label>
            <label>{t('roe.b11')}<DatePicker value={lastDay} onChange={setLastDay} required ariaLabel={t('roe.b11')} /></label>
            <label>{t('roe.b12')}<DatePicker value={periodEnd} onChange={setPeriodEnd} ariaLabel={t('roe.b12')} /></label>
          </div>
          <p className="muted small">{t('roe.newHint')}</p>
          <button className="primary" type="submit" disabled={busy}>{t('payroll.create')}</button>
        </form>
      </section>
      <section className="card list-card">
        <h2>{t('roe.title')}</h2>
        <table className="report">
          <thead><tr><th>{t('payroll.employee')}</th><th>{t('roe.b11')}</th><th>{t('roe.reason')}</th><th>{t('roe.due')}</th><th>{t('roe.serial')}</th><th>{t('payroll.status')}</th></tr></thead>
          <tbody>
            {rows?.length === 0 && <tr><td colSpan={6} className="muted">{t('roe.empty')}</td></tr>}
            {rows?.map((x) => (
              <tr key={x.id}>
                <td><button className="link" type="button" onClick={() => show(x.id)}>{x.employee_name}</button></td>
                <td>{x.last_day}</td><td>{x.reason && `${x.reason} · ${t(`roe.reason.${x.reason}` as TKey)}`}</td><td>{x.status === 'draft' ? x.due : ''}</td><td>{x.serial_no}</td>
                <td><Badge tone={x.status === 'issued' ? 'success' : 'neutral'}>{t(`roe.status.${x.status}` as TKey)}</Badge></td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

/** Dollars with their cents, as they are typed. */
const shown = (r: ROE): ROE => {
  const two = <T extends { amount: string }>(p: T): T => ({ ...p, amount: Number(p.amount).toFixed(2) });
  return { ...r, vacation_amount: Number(r.vacation_amount).toFixed(2), periods: r.periods.map(two), holidays: r.holidays.map(two), other: r.other.map(two) };
};

function Editor({ companyID, id, say, show }: { companyID: string; id: string; say: Say; show: (id: string) => void }) {
  const { t } = useLang();
  const [x, setX] = useState<ROE | null>(null);
  const [dirty, setDirty] = useState(false);
  const release = useLeaveGuard(dirty, (a, b) => newTab(a, b)
    || new URLSearchParams(a.search).get('roe') !== new URLSearchParams(b.search).get('roe'));
  const [busy, setBusy] = useState(false);
  const [serial, setSerial] = useState('');
  const [fillHours, setFillHours] = useState('');
  const [fillAmount, setFillAmount] = useState('');

  useEffect(() => {
    getROE(companyID, id).then((r) => setX(shown(r))).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, id]);

  if (!x) return null;
  const locked = x.status === 'issued';
  const patch = (p: Partial<ROE>) => { setX({ ...x, ...p }); setDirty(true); };
  const period = (i: number, p: Partial<ROEPeriod>) => patch({ periods: x.periods.map((r, k) => (k === i ? { ...r, ...p } : r)) });
  const clean = (r: ROE): ROE => ({
    ...r,
    vacation_amount: r.vacation_amount || '0',
    periods: r.periods.map((p) => ({ ...p, amount: p.amount || '0', hours: p.hours || '0' })),
    holidays: r.holidays.map((h) => ({ ...h, amount: h.amount || '0' })),
    other: r.other.map((o) => ({ ...o, amount: o.amount || '0' })),
  });
  async function act(fn: () => Promise<void>, ok = t('payroll.saved')) {
    setBusy(true);
    try {
      await fn();
      say.ok(ok);
    } catch (e) {
      // It may have been done all the same; what is typed stays.
      if (!dirty) await getROE(companyID, id).then((r) => setX(shown(r)), () => {});
      say.error(e);
    } finally {
      setBusy(false);
    }
  }
  const store = async (r: ROE) => { setX(shown(await saveROE(companyID, clean(r)))); setDirty(false); };
  const save = () => act(() => store(x));
  // Empty: no pay run here and nothing typed, or paid here without hours (a salary).
  const empty = (p: ROEPeriod) => !Number(p.hours) && (p.known ? Number(p.amount) > 0 : !Number(p.amount));
  const missing = x.periods.filter(empty).length;
  const fill = () => patch({
    periods: x.periods.map((p) => (empty(p) ? { ...p, amount: p.known ? p.amount : fillAmount || '0', hours: fillHours || '0' } : p)),
  });
  const hours = Math.ceil(x.periods.reduce((a, p) => a + (Number(p.hours) || 0), 0) - 1e-9);
  const total = x.periods.reduce((a, p) => a + toUnits(p.amount || '0'), 0n);
  const errors = x.issues.some((i) => i.level === 'error');
  const date = (k: 'first_day' | 'last_day' | 'period_end' | 'recall_date' | 'vacation_start' | 'vacation_end', label: TKey, required = true) => (
    <label>{t(label)}<DatePicker value={x[k]} onChange={(v) => patch({ [k]: v })} required={required} disabled={locked} ariaLabel={t(label)} /></label>
  );
  const amounts = (k: 'holidays' | 'other', rows: ROEAmount[], max: number, code: string) => (
    <div className="pr-adjust">
      {rows.map((r, i) => {
        const set = (p: Partial<ROEAmount>) => patch({ [k]: rows.map((o, n) => (n === i ? { ...o, ...p } : o)) });
        return (
          <div key={i}>
            {k === 'other' && (
              <select value={r.code} disabled={locked} aria-label={t('roe.b17c')} onChange={(e) => set({ code: e.target.value, start: '', end: '' })}>
                {MONIES.map((c) => <option key={c} value={c}>{c} · {t(`roe.money.${c}` as TKey)}</option>)}
              </select>
            )}
            {(k === 'holidays' || STARTS.includes(r.code)) && <span className="w-150"><DatePicker value={r.start} onChange={(v) => set({ start: v })} required={k === 'holidays'} disabled={locked} ariaLabel={t('roe.date')} /></span>}
            {k === 'other' && ENDS.includes(r.code) && <span className="w-150"><DatePicker value={r.end} onChange={(v) => set({ end: v })} disabled={locked} ariaLabel={t('roe.dateEnd')} /></span>}
            <input className="w-120 num" inputMode="decimal" disabled={locked} value={text(r.amount)} aria-label={t('payroll.amount')} placeholder={t('payroll.amount')} onChange={(e) => set({ amount: e.target.value })} />
            {!locked && <button className="ghost" type="button" aria-label={t('roe.removeRow')} title={t('roe.removeRow')} onClick={() => patch({ [k]: rows.filter((_, n) => n !== i) })}><X size={14} /></button>}
          </div>
        );
      })}
      {!locked && rows.length < max && <button className="ghost act" type="button" onClick={() => patch({ [k]: [...rows, { code, start: '', end: '', amount: '' }] })}><Plus size={14} /> {t('roe.addRow')}</button>}
      {locked && !rows.length && <span className="muted">–</span>}
    </div>
  );

  return (
    <section className="card roe">
      <div className="pr-bar">
        <button className="ghost act no-print" type="button" onClick={() => show('')}><ArrowLeft size={14} /> {t('common.back')}</button>
        <h2>{t('roe.one')} · {x.employee_name}</h2>
        <Badge tone={locked ? 'success' : 'neutral'}>{t(`roe.status.${x.status}` as TKey)}{x.serial_no && ` ${x.serial_no}`}</Badge>
        <div className="grow" />
        <button className="ghost act no-print" type="button" onClick={() => window.print()}><Printer size={14} /> {t('report.print')}</button>
        {!locked && <button className="primary no-print" type="button" disabled={busy || !dirty} onClick={save}>{t('common.save')}</button>}
      </div>
      {!locked && !dirty && <div className="no-print"><IssueList issues={x.issues} /></div>}

      <form onSubmit={(e) => { e.preventDefault(); save(); }}>
        <div className="form-row">
          {x.amends && <label>{t('roe.b2')}<input className="w-120" value={x.amends} disabled /></label>}
          <label>{t('roe.b3')}<input className="w-90" value={x.employee_no} disabled /></label>
          <label>{t('roe.b6')}
            <select value={x.period_type} disabled={locked} onChange={(e) => patch({ period_type: e.target.value })}>
              {PERIODS.map((p) => <option key={p} value={p}>{p} · {t(`roe.period.${p}` as TKey)}</option>)}
            </select>
          </label>
          {date('first_day', 'roe.b10')}
          {date('last_day', 'roe.b11')}
          {date('period_end', 'roe.b12')}
        </div>
        <div className="form-row">
          <label>{t('roe.b13')}<input className="w-180" value={x.occupation} maxLength={40} disabled={locked} onChange={(e) => patch({ occupation: e.target.value })} /></label>
          <label className="grow">{t('roe.b16')}
            <select value={x.reason} disabled={locked} onChange={(e) => patch({ reason: e.target.value })}>
              <option value="">{t('roe.pickReason')}</option>
              {REASONS.map((r) => <option key={r} value={r}>{r} · {t(`roe.reason.${r}` as TKey)}</option>)}
            </select>
          </label>
          <label>{t('roe.b14')}
            <select value={x.recall} disabled={locked} onChange={(e) => patch({ recall: e.target.value as ROE['recall'] })}>
              {(['U', 'N', 'Y'] as const).map((r) => <option key={r} value={r}>{t(`roe.recall.${r}` as TKey)}</option>)}
            </select>
          </label>
          {x.recall === 'Y' && date('recall_date', 'roe.recallDate')}
        </div>

        <h3 className="pr-group">{t('roe.b15')}</h3>
        <p className="muted small">{t('roe.b15Hint')}</p>
        {!locked && missing > 0 && (
          <div className="form-row no-print">
            <label>{t('roe.fillAmount')}<input className="w-120 num" inputMode="decimal" value={fillAmount} onChange={(e) => setFillAmount(e.target.value)} /></label>
            <label>{t('roe.fillHours')}<input className="w-90 num" inputMode="decimal" value={fillHours} onChange={(e) => setFillHours(e.target.value)} /></label>
            <button type="button" disabled={!fillAmount && !fillHours} onClick={fill}>{t('roe.fill').replace('{n}', String(missing))}</button>
          </div>
        )}
        <div className="roe-periods">
          {x.periods.map((p, i) => (
            <div key={i} className={p.known ? '' : 'unknown'}>
              <span title={p.known ? undefined : t('roe.unknown')}>{i + 1}. {p.end}{!p.known && ' *'}</span>
              <input className="num" inputMode="decimal" disabled={locked} value={text(p.amount)} placeholder="0.00" aria-label={`${t('roe.insurable')} ${p.end}`} onChange={(e) => period(i, { amount: e.target.value })} />
              <input className="num hours" inputMode="decimal" disabled={locked} value={text(p.hours)} placeholder={t('payroll.hours')} aria-label={`${t('payroll.hours')} ${p.end}`} onChange={(e) => period(i, { hours: e.target.value })} />
            </div>
          ))}
        </div>
        <p>
          {t('roe.b15a')} <b>{hours}</b> · {t('roe.b15c')} <b>{fmtUnits(total)}</b>
          {!dirty && <> · {t('roe.b15b')} <b>{fmt(x.block_15b)}</b></>}
          {x.periods.some((p) => !p.known) && <span className="muted small"> · * {t('roe.unknown')}</span>}
        </p>

        <h3 className="pr-group">{t('roe.b17a')}</h3>
        <div className="form-row">
          <label>{t('roe.vacation')}
            <select value={x.vacation_code} disabled={locked} onChange={(e) => patch({ vacation_code: e.target.value })}>
              {['', '1', '2', '3', '4'].map((c) => <option key={c} value={c}>{c && `${c} · `}{t(`roe.vac.${c || '0'}` as TKey)}</option>)}
            </select>
          </label>
          {x.vacation_code > '1' && <label>{t('payroll.amount')}<input className="w-120 num" inputMode="decimal" disabled={locked} value={text(x.vacation_amount)} onChange={(e) => patch({ vacation_amount: e.target.value })} /></label>}
          {x.vacation_code > '2' && date('vacation_start', 'roe.date', false)}
          {x.vacation_code === '3' && date('vacation_end', 'roe.dateEnd', false)}
        </div>
        <div className="roe-two">
          <div><h3 className="pr-group">{t('roe.b17b')}</h3>{amounts('holidays', x.holidays, 10, '')}</div>
          <div><h3 className="pr-group">{t('roe.b17c')}</h3>{amounts('other', x.other, 3, 'Y00')}</div>
        </div>
        <label>{t('roe.b18')}<input value={x.comments} maxLength={160} disabled={locked} onChange={(e) => patch({ comments: e.target.value })} /></label>
        <p className="muted small no-print">{t('roe.b18Hint')}</p>
        <button type="submit" hidden />
      </form>

      <div className="pr-file no-print">
        {locked ? (
          <p className="roe-actions">
            <button type="button" disabled={busy} onClick={() => act(async () => show((await amendROE(companyID, x.id)).id), '')}>{t('roe.amend')}</button>
            <button className="link" type="button" disabled={busy} onClick={async () => {
              if (await confirm({
                title: t('roe.reopenAsk'), body: t('roe.reopenBody'), confirmLabel: t('roe.reopen'), danger: true,
                facts: [[t('payroll.employee'), x.employee_name], [t('roe.serial'), x.serial_no]],
              })) act(() => store({ ...x, status: 'draft' }));
            }}>{t('roe.reopen')}</button>
          </p>
        ) : (
          <>
            <ol>
              <li>
                <button className="primary act" type="button" disabled={busy || dirty || errors} onClick={() => act(() => downloadROE(companyID, x.id), t('roe.downloaded'))}><Download size={14} /> {t('roe.download')}</button>
                {(dirty || errors) && <span className="muted small"> {t(dirty ? 'roe.saveFirst' : 'roe.fixFirst')}</span>}
              </li>
              <li>{t('roe.upload')}</li>
              <li>
                <form className="form-row" onSubmit={(e) => { e.preventDefault(); act(() => store({ ...x, status: 'issued', serial_no: serial })); }}>
                  <label>{t('roe.serial')}<input className="w-120" value={serial} required placeholder="A12345678" onChange={(e) => setSerial(e.target.value)} /></label>
                  <button type="submit" disabled={busy || dirty}>{t('roe.markIssued')}</button>
                </form>
              </li>
            </ol>
            <button className="link danger" type="button" disabled={busy} onClick={async () => {
              if (await confirm({ title: t('roe.delete'), facts: [[t('payroll.employee'), x.employee_name], [t('roe.b11'), x.last_day]], confirmLabel: t('roe.deleteYes'), danger: true })) await act(async () => { await deleteROE(companyID, x.id); release(); show(''); });
            }}>{t('roe.delete')}</button>
          </>
        )}
      </div>
    </section>
  );
}
