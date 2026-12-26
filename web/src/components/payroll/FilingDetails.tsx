import { FormEvent, useEffect, useState } from 'react';
import { getFilingDetails, saveFilingDetails } from '../../lib/api';
import { useLang, type TKey } from '../../lib/i18n';
import { differs, newTab, useLeaveGuard } from '../../lib/leaveGuard';
import type { FilingDetails as Details } from '../../lib/types';
import type { Say } from './EmployeesTab';

const REMITTERS: Details['remitter_type'][] = ['quarterly', 'regular', 'threshold1', 'threshold2'];

/** Who the employer is to the CRA and Service Canada: printed on T4s and ROEs. */
export default function FilingDetails({ companyID, say }: { companyID: string; say: Say }) {
  const { t } = useLang();
  const [d, setD] = useState<Details | null>(null);
  const [saved, setSaved] = useState<Details | null>(null);
  useLeaveGuard(differs(d, saved), newTab);
  const show = (x: Details) => { setD(x); setSaved(x); };

  useEffect(() => {
    getFilingDetails(companyID).then(show).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);
  if (!d) return null;

  async function save(e: FormEvent) {
    e.preventDefault();
    try {
      show(await saveFilingDetails(companyID, d!));
      say.ok(t('payroll.saved') + ' ✓');
    } catch (err) {
      say.error(err);
    }
  }
  const field = (k: keyof Details, className: string, extra?: { placeholder?: string; maxLength?: number; required?: boolean; type?: string }) => (
    <label key={k} className={className.includes('grow') ? 'grow' : undefined}>
      {t(`filing.${k}` as TKey)}
      <input className={className.replace('grow', '').trim()} value={String(d[k])} onChange={(e) => setD({ ...d, [k]: e.target.value })} {...extra} />
    </label>
  );
  return (
    <section className="card">
      <h2>{t('filing.details')}</h2>
      <p className="muted small">{t('filing.detailsHint')}</p>
      <form onSubmit={save}>
        <div className="form-row">
          {field('legal_name', 'grow', { required: true, maxLength: 60 })}
          {field('payroll_account', 'w-180', { placeholder: '123456789 RP 0001' })}
          <label>
            {t('filing.remitter_type')}
            <select value={d.remitter_type} onChange={(e) => setD({ ...d, remitter_type: e.target.value as Details['remitter_type'] })}>
              {REMITTERS.map((r) => <option key={r} value={r}>{t(`filing.remitter.${r}` as TKey)}</option>)}
            </select>
          </label>
        </div>
        <div className="form-row">
          {field('address_line', 'grow', { maxLength: 60 })}
          {field('city', 'w-180', { maxLength: 28 })}
          {field('region', 'w-60', { placeholder: 'BC', maxLength: 2 })}
          {field('postal_code', 'w-90', { placeholder: 'V6B 1A1' })}
        </div>
        <div className="form-row">
          {field('contact_first', 'w-120', { maxLength: 20 })}
          {field('contact_last', 'w-120', { maxLength: 28 })}
          {field('contact_phone', 'w-120', { placeholder: '604 555 0100' })}
          {field('contact_ext', 'w-60')}
          {field('contact_email', 'grow', { type: 'email', maxLength: 60 })}
          {field('rpp_number', 'w-120')}
        </div>
        <button className="primary" type="submit">{t('common.save')}</button>
      </form>
    </section>
  );
}
