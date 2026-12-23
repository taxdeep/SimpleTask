import { useEffect, useState } from 'react';
import { ArrowLeft, Printer } from 'lucide-react';
import { getPayStubs } from '../../lib/api';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import type { PayStub, PayStubs as Stubs } from '../../lib/types';

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));

/** The pay stubs of a finalized run, one per printed page. */
export default function PayStubs({ companyID, runID, onBack, onError }: {
  companyID: string;
  runID: string;
  onBack: () => void;
  onError: (e: unknown) => void;
}) {
  const { t } = useLang();
  const [d, setD] = useState<Stubs | null>(null);
  const [only, setOnly] = useState('');

  useEffect(() => {
    let live = true;
    getPayStubs(companyID, runID).then((x) => { if (live) setD(x); }).catch(onError);
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, runID]);

  // A line with nothing in it (no hours, no pay) needs no stub.
  const stubs = (d?.stubs ?? []).filter((s) => toUnits(s.line.gross) + toUnits(s.line.non_taxable) > 0n);
  return (
    <>
      <div className="pr-bar no-print">
        <button className="ghost act" type="button" onClick={onBack}><ArrowLeft size={14} /> {t('payroll.backToRun')}</button>
        <div className="grow" />
        <select value={only} onChange={(e) => setOnly(e.target.value)} aria-label={t('payroll.employee')}>
          <option value="">{t('payroll.allEmployees')} ({stubs.length})</option>
          {stubs.map((s) => <option key={s.line.id} value={s.line.id}>{s.line.employee_no} · {s.line.employee_name}</option>)}
        </select>
        <button className="primary act" type="button" disabled={!stubs.length} onClick={() => window.print()}>
          <Printer size={14} /> {t('report.print')}
        </button>
      </div>
      {d && stubs.filter((s) => !only || s.line.id === only).map((s) => <Stub key={s.line.id} d={d} s={s} />)}
    </>
  );
}

function Stub({ d, s }: { d: Stubs; s: PayStub }) {
  const { t } = useLang();
  const l = s.line;
  const earnings = (l.earnings ?? []).filter((e) => toUnits(e.amount) > 0n);
  const deductions: [TKey, string, string][] = [
    ['payroll.cpp', l.cpp, s.ytd.cpp],
    ['payroll.cpp2', l.cpp2, s.ytd.cpp2],
    ['payroll.ei', l.ei, s.ytd.ei],
    ['payroll.fedTax', l.federal_tax, s.ytd.federal_tax],
    ['payroll.provTax', l.provincial_tax, s.ytd.provincial_tax],
  ];
  const statutory = deductions.length;
  // One row per type, whether taken from this pay or earlier in the year.
  for (const code of new Set([...(l.deductions ?? []).map((x) => x.type), ...Object.keys(s.ytd.deductions)])) {
    const cur = (l.deductions ?? []).filter((x) => x.type === code).reduce((a, x) => a + Number(x.amount), 0).toFixed(2);
    deductions.push([`payroll.dt.${code}` as TKey, cur, s.ytd.deductions[code] ?? '0']);
  }
  const total = (i: 1 | 2) => fmtUnits(deductions.reduce((a, x) => a + toUnits(x[i]), 0n));
  // A type that appears twice shows its year-to-date once.
  const seen = new Set<string>();
  return (
    <section className="card pay-stub">
      <header>
        <div>
          <h2>{d.company_name}</h2>
          <p className="muted small pre">{d.company_address}</p>
        </div>
        <div className="right">
          <h3>{t('payroll.stub')}</h3>
          <p className="small">{t('payroll.payDate')} <b>{d.run.pay_date}</b></p>
          {d.run.run_no && <p className="small">{t('payroll.runNo')} {d.run.run_no}</p>}
          <p className="small">{t('payroll.period')} {d.run.period_start} – {d.run.period_end}</p>
        </div>
      </header>
      <div className="stub-who">
        <div>
          <b>{l.employee_name}</b> <span className="muted">{l.employee_no}{s.job_title && ` · ${s.job_title}`}</span>
          <p className="muted small pre">{s.address}</p>
        </div>
        <div className="right">
          <span className="muted small">{t('payroll.net')}</span>
          <div className="stub-net">{fmt(l.net)}</div>
          <span className="muted small">{t(`payroll.pay.${l.payment_method}` as TKey)}{l.payment_ref && ` ${l.payment_ref}`}</span>
        </div>
      </div>
      <div className="stub-cols">
        <table className="report">
          <thead><tr>
            <th>{t('payroll.earnings')}</th><th className="num">{t('payroll.hours')}</th><th className="num">{t('payroll.rate')}</th>
            <th className="num">{t('payroll.amount')}</th><th className="num">{t('payroll.ytd')}</th>
          </tr></thead>
          <tbody>
            {earnings.map((e, i) => {
              const first = !seen.has(e.type);
              seen.add(e.type);
              return (
                <tr key={i}>
                  <td>{t(`payroll.et.${e.type}` as TKey)}{e.memo && <span className="muted small"> {e.memo}</span>}</td>
                  <td className="num">{toUnits(e.hours) > 0n ? Number(e.hours) : ''}</td>
                  <td className="num">{toUnits(e.rate) > 0n ? Number(e.rate).toLocaleString('en-CA', { minimumFractionDigits: 2, maximumFractionDigits: 4 }) : ''}</td>
                  <td className="num">{fmt(e.amount)}</td>
                  <td className="num">{first ? fmt(s.ytd.earnings[e.type]) : ''}</td>
                </tr>
              );
            })}
            <tr className="report-total"><td colSpan={3}>{t('payroll.gross')}</td><td className="num">{fmt(l.gross)}</td><td className="num">{fmt(s.ytd.gross)}</td></tr>
          </tbody>
        </table>
        <table className="report">
          <thead><tr>
            <th>{t('payroll.deductions')}</th><th className="num">{t('payroll.amount')}</th><th className="num">{t('payroll.ytd')}</th>
          </tr></thead>
          <tbody>
            {deductions.filter((x, i) => toUnits(x[1]) + toUnits(x[2]) > 0n || (i < statutory && x[0] !== 'payroll.cpp2')).map(([k, cur, ytd]) => (
              <tr key={k}><td>{t(k)}</td><td className="num">{fmt(cur)}</td><td className="num">{fmt(ytd)}</td></tr>
            ))}
            <tr className="report-total"><td>{t('payroll.total')}</td><td className="num">{total(1)}</td><td className="num">{total(2)}</td></tr>
          </tbody>
        </table>
      </div>
      {(l.vacation_method === 'accrue' || toUnits(l.vacation_used) > 0n) && (
        <p className="small muted">
          {t('payroll.vacEarned')} {fmt(l.vacation_accrued)} · {t('payroll.vacUsed')} {fmt(l.vacation_used)} · {t('payroll.vacBalance')} <b>{fmt(l.vacation_balance)}</b>
        </p>
      )}
      <p className="stub-sum">
        {t('payroll.gross')} {fmt(l.gross)}
        {' − '}{t('payroll.deductions')} {total(1)}
        {toUnits(l.tips_paid) > 0n && <>{' − '}{t('payroll.et.tips_paid')} {fmt(l.tips_paid)}</>}
        {toUnits(l.non_taxable) > 0n && <>{' + '}{t('payroll.et.reimbursement')} {fmt(l.non_taxable)}</>}
        {' = '}<b>{t('payroll.net')} {fmt(l.net)}</b>
      </p>
    </section>
  );
}
