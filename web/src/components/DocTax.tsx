import { useEffect, useState } from 'react';
import { calculateTax, type TaxCalc } from '../lib/api';
import { useLang } from '../lib/i18n';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';

/** A draft line as the tax preview needs it: pre-tax amount and tax code. */
export interface TaxDraftLine {
  amount: string;
  tax_code: string;
}

/** Overrides of a bill's tax per code (the vendor invoice's amount). */
export type TaxOverrides = Record<string, string>;

/** The line amount the server computes: qty × price, rounded to cents. */
export function lineAmount(qty: string, price: string): string {
  const q = toUnits(qty || '1');
  const p = toUnits(price);
  // units are 1/10000; q*p is 1/10^8 → round half away from zero to cents.
  const raw = q * p; // 1e-8
  const cents = (raw < 0n ? raw - 500000n : raw + 500000n) / 1000000n;
  return plainUnits(cents * 100n);
}

/**
 * DocTax — the tax block of a document: each tax as posting will compute
 * it (per code, so a GST + PST group shows both) and their sum; the caller
 * shows the total with tax (onTotal). With onOverrides (bills), each tax amount can be set to the vendor
 * invoice's figure; the server puts the difference on that code.
 */
export default function DocTax({
  companyID, date, currency, lines, overrides, onOverrides, onTotal, full, inclusive = false,
}: {
  companyID: string;
  date: string;
  currency: string;
  lines: TaxDraftLine[];
  overrides?: TaxOverrides;
  onOverrides?: (o: TaxOverrides) => void;
  /** The document total including tax (overrides applied), for the caller. */
  onTotal?: (total: string) => void;
  /** Always show the block, with the subtotal and the total. */
  full?: boolean;
  /** The line amounts include their tax: the total is their sum. */
  inclusive?: boolean;
}) {
  const { t } = useLang();
  const [calc, setCalc] = useState<TaxCalc | null>(null);
  const [error, setError] = useState('');
  const key = JSON.stringify([date, lines, inclusive]);

  useEffect(() => {
    const taxed = lines.filter((l) => l.tax_code && toUnits(l.amount) !== 0n);
    if (taxed.length === 0) { setCalc(null); setError(''); return; }
    let live = true;
    const h = setTimeout(() => {
      calculateTax(companyID, date, taxed, inclusive)
        .then((r) => { if (live) { setCalc(r); setError(''); } })
        .catch((e) => { if (live) { setCalc(null); setError(e instanceof Error ? e.message : String(e)); } });
    }, 250);
    return () => { live = false; clearTimeout(h); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, key]);

  const entered = lines.reduce((s, l) => s + toUnits(l.amount), 0n);
  const taxes = calc?.taxes ?? [];
  const taxOf = (code: string, computed: string) => {
    const o = overrides?.[code];
    return o !== undefined && o !== '' ? toUnits(o) : toUnits(computed);
  };
  const taxTotal = taxes.reduce((s, x) => s + taxOf(x.code, x.amount), 0n);
  const subtotal = inclusive ? entered - taxTotal : entered;
  const total = subtotal + taxTotal;

  useEffect(() => { onTotal?.(plainUnits(total)); }, [total]); // eslint-disable-line react-hooks/exhaustive-deps

  function setOverride(code: string, computed: string, v: string) {
    if (!onOverrides) return;
    const next = { ...(overrides ?? {}) };
    if (v === '' || toUnits(v) === toUnits(computed)) delete next[code];
    else next[code] = v;
    onOverrides(next);
  }

  // Nothing taxed: the grid footer already shows the subtotal.
  if (taxes.length === 0 && !error && !full) return null;
  return (
    <div className="doc-tax">
      {full && <div className="doc-tax-row"><span className="lbl">{t('doc.subtotal')}</span><span className="amt">{fmtUnits(subtotal)}</span></div>}
      {taxes.map((x) => {
        const overridden = overrides?.[x.code] !== undefined && taxOf(x.code, x.amount) !== toUnits(x.amount);
        return (
          <div className="doc-tax-row" key={x.code}>
            <span className="lbl">
              {x.code}
              {/* Only a purchase recovers tax, and only a purchase can correct it. */}
              {onOverrides && toUnits(x.recoverable) !== 0n && <span className="muted small"> · {t('doc.recoverable')} {fmtUnits(toUnits(x.recoverable) === toUnits(x.amount) ? taxOf(x.code, x.amount) : toUnits(x.recoverable))}</span>}
            </span>
            {onOverrides ? (
              <span className="amt">
                <input
                  className={`w-100 num ${overridden ? 'overridden' : ''}`}
                  value={overrides?.[x.code] ?? plainUnits(toUnits(x.amount))}
                  title={t('doc.taxAdjustHint')}
                  aria-label={`${x.code} ${t('doc.taxTotal')}`}
                  onChange={(e) => setOverride(x.code, x.amount, e.target.value)}
                />
                {overridden && (
                  <button className="link small" onClick={() => setOverride(x.code, x.amount, '')} title={`${t('doc.taxReset')}: ${fmtUnits(toUnits(x.amount))}`}>↺</button>
                )}
              </span>
            ) : (
              <span className="amt">{fmtUnits(toUnits(x.amount))}</span>
            )}
          </div>
        );
      })}
      {error && <div className="error small">{error}</div>}
      {taxes.length > 1 && !full && (
        <div className="doc-tax-row total"><span className="lbl">{t('doc.taxTotal')}</span><b className="amt">{fmtUnits(taxTotal)} {currency}</b></div>
      )}
      {full && <div className="doc-tax-row total"><span className="lbl">{t('doc.total')}</span><b className="amt">{fmtUnits(total)} {currency}</b></div>}
      {onOverrides && taxes.length > 0 && <div className="muted small">{t('doc.taxAdjustHint')}</div>}
    </div>
  );
}
