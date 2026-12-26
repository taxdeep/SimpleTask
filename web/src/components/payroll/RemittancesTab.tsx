import { Fragment, FormEvent, useEffect, useState } from 'react';
import { Trash2 } from 'lucide-react';
import { useSearchParams } from 'react-router-dom';
import { addRemittance, deleteRemittance, getRemittances } from '../../lib/api';
import { todayStr } from '../../lib/fiscalYear';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import type { Remittances, RemittancePeriod } from '../../lib/types';
import { Badge, type BadgeTone, confirm, DatePicker } from '../../ui';
import type { Say } from './EmployeesTab';
import { fmt, YearNav } from './filing';

/** What each remitting period owes the CRA, when, and what was paid. */
export default function RemittancesTab({ companyID, say, onSettings }: { companyID: string; say: Say; onSettings: () => void }) {
  const { t } = useLang();
  const [params, setParams] = useSearchParams();
  const year = Number(params.get('year')) || Number(todayStr().slice(0, 4));
  const setYear = (y: number) => setParams((p) => { const q = new URLSearchParams(p); q.set('year', String(y)); return q; }, { replace: true });
  const [d, setD] = useState<Remittances | null>(null);
  const [all, setAll] = useState(false);
  const [open, setOpen] = useState('');
  const [paidOn, setPaidOn] = useState(todayStr());
  const [amount, setAmount] = useState('');
  const [reference, setReference] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    setD(null);
    setOpen('');
    getRemittances(companyID, year).then((x) => { if (live) setD(x); }).catch(say.error);
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  const today = todayStr();
  const left = (p: RemittancePeriod) => toUnits(p.total) - toUnits(p.paid);
  const status = (p: RemittancePeriod): [TKey, BadgeTone] => {
    if (toUnits(p.total) === 0n && toUnits(p.paid) === 0n) return ['remit.none', 'neutral'];
    if (left(p) < 0n) return ['remit.over', 'warning'];
    if (left(p) === 0n) return ['remit.paid', 'success'];
    if (p.end >= today) return ['remit.running', 'neutral'];
    if (p.due < today) return ['remit.overdue', 'error'];
    return ['remit.owed', 'info'];
  };
  function start(p: RemittancePeriod) {
    setOpen(p.end);
    setPaidOn(today);
    setAmount(left(p) > 0n ? (Number(p.total) - Number(p.paid)).toFixed(2) : '');
    setReference('');
  }
  async function act(fn: () => Promise<Remittances>) {
    if (busy) return;
    setBusy(true);
    try {
      setD(await fn());
      setOpen('');
      say.ok(t('payroll.saved'));
    } catch (e) {
      say.error(e);
      // It may have been saved all the same: show what is there.
      getRemittances(companyID, year).then(setD).catch(() => {});
    }
    setBusy(false);
  }
  const save = (e: FormEvent) => { e.preventDefault(); act(() => addRemittance(companyID, { period_end: open, paid_on: paidOn, amount, reference })); };

  const rows = (d?.periods ?? []).filter((p) => all || toUnits(p.total) !== 0n || toUnits(p.paid) !== 0n);
  const sum = (k: 'gross' | 'cpp' | 'ei' | 'tax' | 'total' | 'paid') => fmtUnits((d?.periods ?? []).reduce((a, p) => a + toUnits(p[k]), 0n));
  return (
    <section className="card list-card">
      <div className="pr-bar">
        <h2>{t('remit.title')}</h2>
        <YearNav year={year} set={setYear} />
        <div className="grow" />
        {d && <span className="muted small">{t(`filing.remitter.${d.remitter_type}` as TKey)} <button className="link" type="button" onClick={onSettings}>{t('filing.change')}</button></span>}
        <label className="check"><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> {t('remit.all')}</label>
      </div>
      {d && (
        <div className="pr-scroll">
          <table className="report">
            <thead><tr>
              <th>{t('remit.period')}</th><th className="num">{t('payroll.gross')}</th><th className="num" title={t('remit.employeesHint')}>{t('payroll.employees')}</th>
              <th className="num">{t('remit.cpp')}</th><th className="num">{t('remit.ei')}</th><th className="num">{t('remit.tax')}</th>
              <th className="num">{t('remit.total')}</th><th>{t('remit.due')}</th><th className="num">{t('remit.paidAmount')}</th><th>{t('payroll.status')}</th><th />
            </tr></thead>
            <tbody>
              {rows.length === 0 && <tr><td colSpan={11} className="muted">{t('remit.empty')}</td></tr>}
              {rows.map((p) => {
                const [label, tone] = status(p);
                return (
                  <Fragment key={p.end}>
                    <tr>
                      <td className="nowrap">{p.start} – {p.end.slice(5)}</td><td className="num">{fmt(p.gross)}</td><td className="num">{p.employees || ''}</td>
                      <td className="num">{fmt(p.cpp)}</td><td className="num">{fmt(p.ei)}</td><td className="num">{fmt(p.tax)}</td>
                      <td className="num"><b>{fmt(p.total)}</b></td><td className="nowrap">{p.due}</td><td className="num">{fmt(p.paid)}</td>
                      <td><Badge tone={tone}>{t(label)}</Badge></td>
                      <td>{open !== p.end && <button className="link nowrap" type="button" onClick={() => start(p)}>{t('remit.record')}</button>}</td>
                    </tr>
                    {p.payments.map((x) => (
                      <tr key={x.id} className="pr-sub">
                        <td colSpan={8}>{t('remit.paidOn')} {x.paid_on}{x.reference && ` · ${x.reference}`}</td>
                        <td className="num">{fmt(x.amount)}</td><td />
                        <td><button className="ghost danger" type="button" disabled={busy} title={t('remit.remove')} aria-label={t('remit.remove')} onClick={async () => {
                          if (await confirm({ title: t('remit.removeAsk').replace('{amt}', fmt(x.amount)).replace('{d}', x.paid_on),
                            facts: [[t('remit.period'), `${p.start} – ${p.end}`], ...(x.reference ? [[t('remit.reference'), x.reference] as [string, string]] : [])], confirmLabel: t('remit.remove'), danger: true })) act(() => deleteRemittance(companyID, x.id));
                        }}><Trash2 size={14} /></button></td>
                      </tr>
                    ))}
                    {open === p.end && (
                      <tr className="pr-sub"><td colSpan={11}>
                        <form className="form-row" onSubmit={save}>
                          <label>{t('remit.paidOn')}<DatePicker value={paidOn} onChange={setPaidOn} required ariaLabel={t('remit.paidOn')} /></label>
                          <label>{t('payroll.amount')}<input className="w-120 num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} required autoFocus /></label>
                          <label className="grow">{t('remit.reference')}<input value={reference} maxLength={100} onChange={(e) => setReference(e.target.value)} /></label>
                          <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
                          <button className="ghost" type="button" onClick={() => setOpen('')}>{t('common.cancel')}</button>
                        </form>
                      </td></tr>
                    )}
                  </Fragment>
                );
              })}
              {rows.length > 0 && (
                <tr className="report-total">
                  <td>{t('payroll.total')}</td><td className="num">{sum('gross')}</td><td /><td className="num">{sum('cpp')}</td><td className="num">{sum('ei')}</td>
                  <td className="num">{sum('tax')}</td><td className="num">{sum('total')}</td><td /><td className="num">{sum('paid')}</td><td colSpan={2} />
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
      {d && <p className="muted small">{t('remit.hint').replace('{a}', d.account).replace('{b}', fmt(d.balance))}</p>}
    </section>
  );
}
