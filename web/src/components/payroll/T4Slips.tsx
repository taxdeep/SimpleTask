import { ArrowLeft, Printer } from 'lucide-react';
import { useLang } from '../../lib/i18n';
import { toUnits } from '../../lib/money';
import type { T4Print, T4Slip } from '../../lib/types';

/**
 * The employees' copies: the CRA's T4 (26) slip redrawn, two per sheet, with
 * its wording, whatever language the app is in. The CRA accepts customized
 * slips that resemble its own (information circular IC97-2R). The payroll
 * account number (box 54) stays blank on the employee's copy.
 */
export default function T4Slips({ d, onBack }: { d: T4Print; onBack: () => void }) {
  const { t } = useLang();
  return (
    <>
      <div className="pr-bar no-print">
        <button className="ghost act" type="button" onClick={onBack}><ArrowLeft size={14} /> {t('common.back')}</button>
        <span className="muted small grow">{t('t4.printHint')}</span>
        <button className="primary act" type="button" disabled={!d.slips.length} onClick={() => window.print()}><Printer size={14} /> {t('report.print')}</button>
      </div>
      {d.slips.map((s) => (
        <section className="t4-sheet" key={`${s.employee_id}/${s.province}`}>
          <Slip d={d} s={s} />
          <hr />
          <Slip d={d} s={s} />
          <p className="t4-notes">
            Box 14 – line 10100. Box 16 – lines 30800 and 22215. Box 16A – line 22215. Box 18 – line 31200. Box 20 – line 20700. Box 22 – line 43700.
            Code 42 – line 10120, already included in box 14. Box 44 – line 21200. Box 52 – line 20600. Codes 66 and 67 – line 13000. Code 77 – line 22900.
            Code 85 – line 33099. Codes 30, 32, 34, 36 and 40 are for Canada Revenue Agency use only and already included in box 14.
          </p>
        </section>
      ))}
    </>
  );
}

function Flag() {
  // The government's signature asks for the flag beside the agency's name.
  return (
    <svg viewBox="0 0 64 32" className="t4-flag" role="img" aria-label="Flag of Canada">
      <path d="M0 0h16v32H0zM48 0h16v32H48z" />
      <path d="M32 4l-2.300 4.300-2.500-1.300 1.200 6.200-3-3.200-.7 1.700-3.400-.7 1.200 3.500-1.600.9 5.500 4.500-.8 1.900 5.700-.9L31 28h2l-.3-7.100 5.700.9-.8-1.900 5.500-4.500-1.600-.9 1.200-3.500-3.400.7-.7-1.700-3 3.200 1.200-6.200-2.500 1.300z" />
    </svg>
  );
}

function Box({ n, title, value, className = '' }: { n: string; title: string; value: string; className?: string }) {
  return <div className={`t4-box ${className}`}><span>{title}</span><div><i>{n}</i><b>{value}</b></div></div>;
}

function Slip({ d, s }: { d: T4Print; s: T4Slip }) {
  // An amount of zero is left blank, except where the CRA wants it shown.
  const m = (v: string, zero = false) => (toUnits(v) === 0n && !zero ? '' : Number(v).toFixed(2));
  const sin = s.sin ? `${s.sin.slice(0, 3)} ${s.sin.slice(3, 6)} ${s.sin.slice(6)}` : '';
  const codes = Array.from({ length: 6 }, (_, i) => s.other[i]);
  return (
    <div className="t4-slip" lang="en">
      <div className="t4-side"><b>Protected B</b> when completed</div>
      <div className="t4-left">
        <div className="t4-name"><span>Employer's name</span><p>{d.employer}</p></div>
        <Box n="54" title="Employer's account number" value="" className="wide" />
        <div className="t4-row">
          <Box n="12" title="Social insurance number" value={sin} />
          <div className="t4-exempt"><span>Exempt</span><div><i>28</i>
            <label>CPP/QPP<b>{s.cpp_exempt ? 'X' : ''}</b></label><label>EI<b>{s.ei_exempt ? 'X' : ''}</b></label><label>PPIP<b /></label>
          </div></div>
        </div>
        <div className="t4-name tall"><span><b>Employee's name and address</b></span>
          <p><b>{s.last_name.toUpperCase()}</b>, {s.first_name}{'\n'}{s.address_line}{'\n'}{[s.city, s.region, s.postal_code].filter(Boolean).join(' ')}</p>
        </div>
      </div>
      <div className="t4-mid">
        <div className="t4-agency"><Flag /><span>Canada Revenue<br />Agency</span></div>
        <Box n="" title="Year" value={String(d.year)} />
        <Box n="45" title="Employer-offered dental benefits" value={s.dental_code ? String(s.dental_code) : ''} />
        <Box n="10" title="Province of employment" value={s.province} />
        <Box n="29" title="Employment code" value="" />
      </div>
      <div className="t4-right">
        <div className="t4-title"><b>T4</b><strong>Statement of Remuneration Paid</strong></div>
        <Box n="14" title="Employment income" value={m(s.income, true)} />
        <Box n="22" title="Income tax deducted" value={m(s.tax)} />
        <Box n="16" title="Employee's CPP contributions" value={m(s.cpp)} />
        <Box n="17" title="Employee's QPP contributions" value="" />
        <Box n="16A" title="Employee's second CPP contributions" value={m(s.cpp2)} />
        <Box n="17A" title="Employee's second QPP contributions" value="" />
        <Box n="24" title="EI insurable earnings" value={m(s.insurable, true)} />
        <Box n="26" title="CPP/QPP pensionable earnings" value={m(s.pensionable, true)} />
        <Box n="18" title="Employee's EI premiums" value={m(s.ei)} />
        <Box n="44" title="Union dues" value={m(s.union_dues)} />
        <Box n="20" title="RPP contributions" value={m(s.rpp)} />
        <Box n="46" title="Charitable donations" value={m(s.donations)} />
        <Box n="52" title="Pension adjustment" value={m(s.pension_adj)} />
        <Box n="50" title="RPP or DPSP registration number" value={s.rpp_number} />
      </div>
      <div className="t4-other">
        <span>Other information</span>
        {codes.map((c, i) => <div key={i}><i>{c?.code ?? ''}</i><b>{c ? m(c.amount) : ''}</b></div>)}
      </div>
      <div className="t4-foot"><span>T4 (26)</span><span>Privacy Act, personal information bank numbers CRA PPU 005 and CRA PPU 047</span></div>
    </div>
  );
}
