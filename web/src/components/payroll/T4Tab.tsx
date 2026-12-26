import { Fragment, FormEvent, useEffect, useState } from 'react';
import { ChevronDown, ChevronRight, Download, Plus, Printer, Scale, X } from 'lucide-react';
import { useSearchParams } from 'react-router-dom';
import { discardT4, downloadT4, getT4, markT4Filed, prepareT4, printT4, setT4Adjustments } from '../../lib/api';
import { todayStr } from '../../lib/fiscalYear';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import type { T4Adjustment, T4Filing, T4Print, T4Return, T4Slip } from '../../lib/types';
import type { Say } from './EmployeesTab';
import { fmt, IssueList, text, YearNav } from './filing';
import T4Compare from './T4Compare';
import T4Slips from './T4Slips';
import { Badge, confirm, DatePicker } from '../../ui';

const BADGE = { new: 'info', filed: 'success', changed: 'warning', removed: 'error' } as const;

/** A tax year's T4 slips, summary and files for the CRA. */
export default function T4Tab({ companyID, say, onSettings }: { companyID: string; say: Say; onSettings: () => void }) {
  const { t } = useLang();
  const [params, setParams] = useSearchParams();
  // Until March, last year's slips are the ones being worked on.
  const [y, m] = todayStr().split('-').map(Number);
  const year = Number(params.get('year')) || (m <= 3 ? y - 1 : y);
  const setYear = (n: number) => setParams((p) => { const q = new URLSearchParams(p); q.set('year', String(n)); return q; }, { replace: true });
  const compare = params.get('view') === 'compare';
  const setCompare = (on: boolean) => setParams((p) => { const q = new URLSearchParams(p); if (on) q.set('view', 'compare'); else q.delete('view'); return q; });
  const [r, setR] = useState<T4Return | null>(null);
  const [open, setOpen] = useState('');
  const [print, setPrint] = useState<T4Print | null>(null);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    setR(null);
    setOpen('');
    getT4(companyID, year).then((x) => { if (live) setR(x); }).catch(say.error);
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  async function act<T>(fn: () => Promise<T>, then?: (x: T) => void, ok = t('payroll.saved')) {
    setBusy(true);
    try {
      const x = await fn();
      then?.(x);
      say.ok(ok);
    } catch (e) {
      await getT4(companyID, year).then(setR, () => {}); // it may have been done all the same
      say.error(e);
    } finally {
      setBusy(false);
    }
  }
  const showPrint = (ids: string[]) => act(() => printT4(companyID, year, ids), setPrint, '');

  if (print) return <T4Slips d={print} onBack={() => setPrint(null)} />;
  const bar = (
    <div className="pr-bar">
      <h2>{t('t4.title')}</h2>
      <YearNav year={year} set={setYear} />
      <div className="grow" />
      {r && <button className="ghost act" type="button" onClick={() => { say.ok(''); setCompare(true); }}><Scale size={14} /> {t('t4c.open.button')}</button>}
      {r && r.slips.some((s) => s.status !== 'removed') && (
        <button className="ghost act" type="button" disabled={busy} onClick={() => showPrint([])}><Printer size={14} /> {t('t4.print')}</button>
      )}
    </div>
  );
  if (!r) return <section className="card">{bar}</section>;
  if (compare) return <T4Compare companyID={companyID} r={r} say={say} onBack={() => { say.ok(''); setCompare(false); }} />;

  const count = (s: T4Slip['status']) => r.slips.filter((x) => x.status === s).length;
  const fresh = count('new');
  const amended = count('changed') + count('removed');
  const prepared = r.filings.find((f) => f.status === 'prepared');
  const key = (s: T4Slip) => `${s.employee_id}/${s.province}`;
  const diff = toUnits(r.totals.total) - toUnits(r.totals.remitted);
  return (
    <>
      <section className="card">
        {bar}
        <div className="pr-cards four">
          <div><span>{t('t4.slips')}</span><b>{r.totals.slips}</b><span>{t('t4.due').replace('{d}', r.due)}</span></div>
          <div><span>{t('t4.line80')}</span><b>{fmt(r.totals.total)}</b><span>{t('t4.line80Hint')}</span></div>
          <div><span>{t('t4.line82')}</span><b>{fmt(r.totals.remitted)}</b><span>{t('t4.line82Hint')}</span></div>
          <div><span>{t('t4.diff')}</span><b>{fmtUnits(diff)}</b><span>{t('t4.diffHint')}</span></div>
        </div>
        <IssueList issues={r.issues ?? []} />
        {(r.issues ?? []).some((i) => /^no_(payroll|contact|employer)/.test(i.code)) && (
          <p><button className="link" type="button" onClick={onSettings}>{t('filing.fill')}</button></p>
        )}
        {prepared ? (
          <Prepared f={prepared} busy={busy}
            download={() => act(() => downloadT4(companyID, prepared.id), undefined, t('t4.downloaded'))}
            discard={async () => {
              if (await confirm({ title: t('t4.discardAsk').replace('{n}', String(prepared.totals.slips)), body: t('t4.discardBody'), confirmLabel: t('t4.discard'), danger: true })) act(() => discardT4(companyID, prepared.id), setR);
            }}
            filed={(on, conf) => act(() => markT4Filed(companyID, prepared.id, on, conf), setR)} />
        ) : (fresh > 0 || amended > 0) && (
          <div className="pr-file">
            {fresh > 0 && (
              <button className="primary" type="button" disabled={busy} onClick={() => act(() => prepareT4(companyID, year, 'original', ''), setR)}>
                {t('t4.prepare').replace('{n}', String(fresh))}
              </button>
            )}
            {amended > 0 && (
              <form className="form-row" onSubmit={(e: FormEvent) => { e.preventDefault(); act(() => prepareT4(companyID, year, 'amended', note), (x) => { setR(x); setNote(''); }); }}>
                <label className="grow">{t('t4.note')}<input value={note} maxLength={500} required placeholder={t('t4.notePh')} onChange={(e) => setNote(e.target.value)} /></label>
                <button className="primary" type="submit" disabled={busy}>{t('t4.prepareAmended').replace('{n}', String(amended))}</button>
              </form>
            )}
          </div>
        )}
        {r.filings.some((f) => f.status === 'filed') && (
          <table className="report">
            <thead><tr><th>{t('t4.filedOn')}</th><th>{t('t4.kind')}</th><th className="num">{t('t4.slips')}</th><th className="num">{t('t4.box.14')}</th><th>{t('t4.confirmation')}</th><th>{t('t4.note')}</th><th /></tr></thead>
            <tbody>
              {r.filings.filter((f) => f.status === 'filed').map((f) => (
                <tr key={f.id}>
                  <td>{f.filed_on}</td>
                  <td>{t(`t4.kind.${f.kind}` as TKey)}{f.cancelled > 0 && ` · ${t('t4.cancelled').replace('{n}', String(f.cancelled))}`}</td>
                  <td className="num">{f.totals.slips}</td><td className="num">{fmt(f.totals.income)}</td><td>{f.confirmation}</td><td>{f.note}</td>
                  <td className="nowrap">
                    <button className="link" type="button" disabled={busy} onClick={() => act(() => downloadT4(companyID, f.id), undefined, t('t4.downloaded'))}>{t('t4.download')}</button>
                    {f.id === r.filings[0].id && <>{' · '}<button className="link" type="button" disabled={busy} onClick={async () => {
                      if (await confirm({
                        title: t('t4.unfileAsk'), body: t('t4.unfileBody'), confirmLabel: t('t4.unfile'), danger: true,
                        facts: [[t('t4.filedOn'), f.filed_on ?? ''], [t('t4.slips'), String(f.totals.slips)], ...(f.confirmation ? [[t('t4.confirmation'), f.confirmation] as [string, string]] : [])],
                      })) act(() => markT4Filed(companyID, f.id, '', ''), setR);
                    }}>{t('t4.unfile')}</button></>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section className="card list-card">
        <h2>{t('t4.slipList')}</h2>
        <div className="pr-scroll">
          <table className="report">
            <thead><tr>
              <th /><th>{t('payroll.employee')}</th><th title={t('t4.box.10')}>10</th>
              {['14', '16', '16A', '18', '22', '24', '26'].map((b) => <th key={b} className="num">{b}<span className="pr-hint muted">{t(`t4.box.${b}` as TKey)}</span></th>)}
              <th>{t('t4.others')}</th><th>{t('payroll.status')}</th><th />
            </tr></thead>
            <tbody>
              {r.slips.length === 0 && <tr><td colSpan={13} className="muted">{t('t4.empty')}</td></tr>}
              {r.slips.map((s) => {
                const errors = s.issues.filter((i) => i.level === 'error').length;
                const others = [['20', s.rpp], ['44', s.union_dues], ['46', s.donations], ['52', s.pension_adj], ...s.other.map((o) => [o.code, o.amount])]
                  .filter((o) => toUnits(o[1]) !== 0n);
                const isOpen = open === key(s);
                return (
                  <Fragment key={key(s)}>
                    <tr>
                      <td>{s.status !== 'removed' && (
                        <button className="ghost" type="button" aria-expanded={isOpen} aria-label={t('t4.edit').replace('{n}', `${s.first_name} ${s.last_name}`)} onClick={() => setOpen(isOpen ? '' : key(s))}>
                          {isOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                        </button>
                      )}</td>
                      <td>{s.last_name}, {s.first_name}<span className="pr-hint muted">{s.employee_no}</span></td>
                      <td>{s.province}</td>
                      {[s.income, s.cpp, s.cpp2, s.ei, s.tax, s.insurable, s.pensionable].map((v, i) => <td key={i} className="num">{fmt(v)}</td>)}
                      <td className="small">{others.map((o) => `${o[0]}: ${fmt(o[1])}`).join(' · ')}</td>
                      <td className="nowrap">
                        <Badge tone={BADGE[s.status]}>{t(`t4.status.${s.status}` as TKey)}</Badge>
                        {s.issues.length > 0 && <> <Badge tone={errors ? 'error' : 'warning'} onClick={() => setOpen(key(s))}>{t('t4.check').replace('{n}', String(s.issues.length))}</Badge></>}
                      </td>
                      <td>{s.status !== 'removed' && <button className="ghost" type="button" disabled={busy} title={t('t4.printOne')} aria-label={t('t4.printOne')} onClick={() => showPrint([s.employee_id])}><Printer size={14} /></button>}</td>
                    </tr>
                    {isOpen && (
                      <tr className="pr-sub"><td /><td colSpan={12}>
                        <IssueList issues={s.issues} />
                        <Adjust key={key(s)} slip={s} boxes={r.boxes} busy={busy}
                          other={r.slips.find((x) => x !== s && x.employee_id === s.employee_id && (x.adjustments ?? []).length > 0)?.province ?? ''}
                          save={(as) => act(() => setT4Adjustments(companyID, year, s.employee_id, as), setR)} />
                      </td></tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
        {r.no_slip.length > 0 && <p className="muted small">{t('t4.noSlip').replace('{n}', r.no_slip.join(', '))}</p>}
      </section>
    </>
  );
}

/** A file that is ready: download it, upload it to the CRA, say so. */
function Prepared({ f, busy, download, discard, filed }: { f: T4Filing; busy: boolean; download: () => void; discard: () => void; filed: (on: string, confirmation: string) => void }) {
  const { t } = useLang();
  const [on, setOn] = useState(todayStr());
  const [confirmation, setConfirmation] = useState('');
  return (
    <div className="pr-file">
      <p><b>{t('t4.ready')}</b> {t(`t4.kind.${f.kind}` as TKey)} · {t('t4.readySlips').replace('{n}', String(f.totals.slips))}</p>
      <ol>
        <li><button className="primary act" type="button" disabled={busy} onClick={download}><Download size={14} /> {t('t4.download')}</button></li>
        <li>{t('t4.upload')}</li>
        <li>
          <form className="form-row" onSubmit={(e) => { e.preventDefault(); filed(on, confirmation); }}>
            <label>{t('t4.filedOn')}<DatePicker value={on} onChange={setOn} required ariaLabel={t('t4.filedOn')} /></label>
            <label className="grow">{t('t4.confirmation')}<input value={confirmation} maxLength={100} onChange={(e) => setConfirmation(e.target.value)} /></label>
            <button type="submit" disabled={busy}>{t('t4.markFiled')}</button>
          </form>
        </li>
      </ol>
      <button className="link danger" type="button" disabled={busy} onClick={discard}>{t('t4.discard')}</button>
    </div>
  );
}

/** Amounts payroll does not know. They belong to the employee's year, not to one slip. */
function Adjust({ slip, boxes, other, busy, save }: { slip: T4Slip; boxes: string[]; other: string; busy: boolean; save: (as: T4Adjustment[]) => void }) {
  const { t } = useLang();
  const [rows, setRows] = useState<T4Adjustment[]>(slip.adjustments ?? []);
  if (other) return <p className="muted small">{t('t4.adjustOther').replace('{p}', other)}</p>;
  const patch = (i: number, x: Partial<T4Adjustment>) => setRows(rows.map((r, k) => (k === i ? { ...r, ...x } : r)));
  const free = boxes.filter((b) => !rows.some((r) => r.box === b));
  return (
    <form className="pr-adjust" onSubmit={(e) => { e.preventDefault(); save(rows.map((r) => ({ ...r, amount: r.amount || '0' }))); }}>
      <p className="muted small">{t('t4.adjustHint')}</p>
      {rows.map((r, i) => (
        <div key={i}>
          <select value={r.box} aria-label={t('t4.box')} onChange={(e) => patch(i, { box: e.target.value })}>
            {boxes.filter((b) => b === r.box || free.includes(b)).map((b) => <option key={b} value={b}>{b} · {t(`t4.box.${b}` as TKey)}</option>)}
          </select>
          <input className="w-120 num" inputMode="decimal" aria-label={t('payroll.amount')} value={text(r.amount)} onChange={(e) => patch(i, { amount: e.target.value })} required />
          <button className="ghost" type="button" aria-label={t('t4.removeAdjust')} title={t('t4.removeAdjust')} onClick={() => setRows(rows.filter((_, k) => k !== i))}><X size={14} /></button>
        </div>
      ))}
      <div>
        <button className="ghost act" type="button" disabled={!free.length} onClick={() => setRows([...rows, { box: free.includes('40') ? '40' : free[0], amount: '' }])}><Plus size={14} /> {t('t4.addAdjust')}</button>
        <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
      </div>
    </form>
  );
}
