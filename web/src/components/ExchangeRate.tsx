import { useEffect, useState } from 'react';
import { currencyRate } from '../lib/api';
import { useLang } from '../lib/i18n';
import { fmtUnits } from '../lib/money';

/** A typed rate this far from the published one is probably a slip. */
const FAR = 0.1;
const isRate = (s: string) => /^(\d+\.?\d*|\.\d+)$/.test(s.trim()) && Number(s) > 0;

export interface ExchangeRate {
  /** The document is in a foreign currency, so it has a rate. */
  foreign: boolean;
  currency: string;
  base: string;
  /** The published rate of the date, "" while unknown. */
  auto: string;
  /** What the user typed; null while the published rate is used. */
  typed: string | null;
  setTyped: (v: string | null) => void;
  /** There is no published rate for the date. */
  missing: boolean;
  /** For the request: "" lets the server use the published rate. */
  value: string;
  /** Why it cannot be posted, "" when it can. */
  problem: string;
  /** An amount in the base currency, for display; "" while unknown. */
  inBase: (units: bigint) => string;
}

/** The exchange rate of a document being entered: the published one of its date, or one typed over it. */
export function useExchangeRate(companyID: string, currency: string, base: string, date: string): ExchangeRate {
  const { t } = useLang();
  const foreign = !!base && !!currency && currency !== base;
  const [own, setOwn] = useState({ currency: '', rate: '' });
  const [found, setFound] = useState({ key: '', rate: '' });
  const key = foreign && date ? `${currency}|${date}` : '';

  useEffect(() => {
    if (!key) return;
    let live = true;
    currencyRate(companyID, currency, date)
      .then((r) => live && setFound({ key, rate: String(parseFloat(r.rate)) }))
      .catch(() => live && setFound({ key, rate: '' }));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, key]);

  // A typed rate belongs to its currency; the date may still change under it.
  const typed = foreign && own.currency === currency ? own.rate : null;
  const auto = found.key === key ? found.rate : '';
  const missing = foreign && found.key === key && !found.rate;
  const problem = !foreign ? '' : typed !== null ? (isRate(typed) ? '' : t('rate.bad')) : missing ? t('ledger.rateMissing') : '';
  const used = Number(typed ?? auto);
  return {
    foreign, currency, base, auto, typed, missing, problem,
    setTyped: (v) => setOwn(v === null ? { currency: '', rate: '' } : { currency, rate: v }),
    value: typed?.trim() ?? '',
    inBase: (u) => (foreign && used > 0 ? `${fmtUnits(BigInt(Math.round(Number(u) * used)))} ${base}` : ''),
  };
}

/** The rate field of a document form; nothing in the base currency. */
export function RateField({ fx, onTouched }: { fx: ExchangeRate; onTouched?: () => void }) {
  const { t } = useLang();
  if (!fx.foreign) return null;
  const label = t('rate.label').replace('{cur}', fx.currency).replace('{base}', fx.base);
  const off = fx.typed !== null && isRate(fx.typed) && fx.auto ? Number(fx.typed) / Number(fx.auto) - 1 : 0;
  const far = Math.abs(off) > FAR;
  return (
    <div className="fld fx-rate">
      <span>{label}</span>
      <input className={`num ${fx.typed !== null && !isRate(fx.typed) ? 'invalid' : ''}`} inputMode="decimal" autoComplete="off" aria-label={label}
        value={fx.typed ?? fx.auto}
        // Emptied, it goes back to the published rate.
        onChange={(e) => { fx.setTyped(e.target.value.replace(/,/g, '')); onTouched?.(); }}
        onBlur={() => { if (fx.typed !== null && (!fx.typed.trim() || fx.typed.trim() === fx.auto)) fx.setTyped(null); }} />
      {fx.typed === null
        ? <small className={fx.missing ? 'ar-late' : 'muted'}>{t(fx.missing ? 'ledger.rateMissing' : 'rate.auto')}</small>
        : (
          <small className={far ? 'ar-late' : 'muted'}>
            {fx.auto && t('rate.published').replace('{rate}', fx.auto)}
            {far && ` · ${t('rate.far').replace('{n}', `${off > 0 ? '+' : ''}${(off * 100).toFixed(0)}`)}`}
            {fx.auto && <> · <button type="button" className="link" onClick={() => fx.setTyped(null)}>{t('rate.reset')}</button></>}
          </small>
        )}
    </div>
  );
}
