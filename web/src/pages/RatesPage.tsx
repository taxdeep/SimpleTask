import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { listRates, ratesStatus } from '../lib/api';
import { currencyChoices } from '../lib/currencies';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { addDays } from '../lib/reportPeriods';
import type { DayRate, RatesStatus } from '../lib/types';
import { DatePicker } from '../ui';
import ActionError from '../components/ActionError';

/** At least four decimals, nothing rounded away. */
const fmtRate = (r: string) => {
  const [int, frac = ''] = r.split('.');
  return `${int}.${frac.padEnd(4, '0')}`;
};
const when = (s: string) => new Date(s).toLocaleString('sv-SE').slice(0, 16);

/**
 * The exchange rates stored so far: the newest one of each enabled currency,
 * and one currency's daily rates. They are fetched when a document needs them.
 */
export default function RatesPage() {
  const { companyID = '' } = useParams();
  const { t, lang } = useLang();
  const today = todayStr();
  const [st, setSt] = useState<RatesStatus | null>(null);
  const [cur, setCur] = useState('');
  const [from, setFrom] = useState(addDays(today, -30));
  const [to, setTo] = useState(today);
  const [days, setDays] = useState<DayRate[] | null>(null);
  const [error, setError] = useState('');

  const msg = (e: unknown) => (e instanceof Error ? e.message : t('common.loadFailed'));
  useEffect(() => {
    ratesStatus(companyID).then(setSt).catch((e) => setError(msg(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  const shown = st?.currencies.some((c) => c.currency === cur) ? cur : st?.currencies[0]?.currency ?? '';
  useEffect(() => {
    if (!shown || !from || !to || from > to) return;
    let live = true;
    listRates(companyID, shown, from, to).then((r) => live && setDays(r)).catch((e) => live && setError(msg(e)));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, shown, from, to, st]);

  const source = (s: string) => (['boc', 'ecb', 'manual'].includes(s) ? t(`fx.source.${s}` as TKey) : s);
  const nameOf = (c: string) => currencyChoices(lang, [c])[0].hint ?? '';
  const none = st && st.currencies.length === 0;
  return (
    <div className="page">
      <main className="content fx-page">
        <div className="ops-head">
          <h2>{t('fx.title')}</h2>
        </div>
        <ActionError text={error} />
        {!st && !error && <p className="muted">{t('common.loading')}</p>}

        {none && (
          <section className="card list-card">
            <p>{t('fx.none')} <Link to={`/c/${companyID}/profile`}>{t('nav.profile')} »</Link></p>
          </section>
        )}

        {st && !none && (
          <>
            <section className="card list-card">
              <p className="muted small">{t('fx.auto').replace('{s}', source(st.source))}</p>
              <table className="report">
                <thead>
                  <tr>
                    <th>{t('fx.currency')}</th>
                    <th className="num">{t('fx.rate').replace('{b}', st.base)}</th>
                    <th className="num">{t('fx.change')}</th>
                    <th>{t('fx.date')}</th>
                    <th>{t('fx.source')}</th>
                  </tr>
                </thead>
                <tbody>
                  {st.currencies.map((c) => {
                    const pct = c.rate && c.previous ? (Number(c.rate) / Number(c.previous) - 1) * 100 : null;
                    return (
                      <tr key={c.currency} className={c.currency === shown ? 'fx-on' : ''}>
                        <td>
                          <button className="link" type="button" onClick={() => setCur(c.currency)}>{c.currency}</button>{' '}
                          <span className="muted">{nameOf(c.currency)}</span>
                        </td>
                        <td className="num">{c.rate ? fmtRate(c.rate) : <span className="muted">{t('fx.noRate')}</span>}</td>
                        <td className="num muted">{pct === null ? '' : `${pct > 0 ? '+' : ''}${pct.toFixed(2)}%`}</td>
                        <td className="nowrap">{c.date}</td>
                        <td className="muted">{c.source && source(c.source)}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
              <p className="muted small">{t('fx.rule')}</p>
            </section>

            <section className="card list-card">
              <div className="ops-head">
                <h2>{t('fx.history').replace('{c}', shown)}</h2>
                <div className="grow" />
                <label className="fx-date"><span>{t('report.from')}</span><DatePicker value={from} onChange={setFrom} ariaLabel={t('report.from')} /></label>
                <label className="fx-date"><span>{t('report.to')}</span><DatePicker value={to} onChange={setTo} ariaLabel={t('report.to')} /></label>
              </div>
              <table className="report">
                <thead>
                  <tr>
                    <th>{t('fx.date')}</th>
                    <th className="num">1 {shown} = {st.base}</th>
                    <th>{t('fx.source')}</th>
                    <th>{t('fx.recorded')}</th>
                  </tr>
                </thead>
                <tbody>
                  {days?.length === 0 && <tr><td colSpan={4} className="muted">{t('fx.empty')}</td></tr>}
                  {days?.map((d) => (
                    <tr key={d.date}>
                      <td className="nowrap">{d.date}</td>
                      <td className="num">{fmtRate(d.rate)}</td>
                      <td className="muted">{source(d.source)}</td>
                      <td className="muted nowrap">{when(d.recorded_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          </>
        )}
      </main>
    </div>
  );
}
