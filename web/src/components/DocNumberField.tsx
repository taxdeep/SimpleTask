import { useEffect, useState } from 'react';
import { nextNumber, useDocText, type DocKind, type Mod, type NextNumber } from '../lib/docs';
import { formatNumber, runningNumber } from '../lib/numbering';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { Checkbox } from '../ui';

export interface DocNumber {
  /** Empty: the server gives the next number. */
  no: string;
  /** Go on from the typed number; only asked when it is ahead of the sequence. */
  goOn: boolean;
}

/**
 * The number of a new document: the next one as a placeholder (it follows the
 * year of the date where a type is numbered by year), and, once a number is
 * typed that skips ahead, whether to go on from there.
 */
export function DocNumberField({ companyID, mod, kind, date, value, onChange }: {
  companyID: string;
  mod: Mod;
  kind: DocKind;
  date: string;
  value: DocNumber;
  onChange: (v: DocNumber) => void;
}) {
  const m = useDocText(mod);
  const [next, setNext] = useState<NextNumber | null>(null);
  const year = /^\d{4}-\d{2}-\d{2}$/.test(date) ? date.slice(0, 4) : '';
  useEffect(() => {
    if (!year) return;
    let live = true;
    // Only shows what the number will be.
    nextNumber(companyID, mod, kind, `${year}-01-01`).then((n) => live && setNext(n)).catch(() => {});
    return () => {
      live = false;
    };
  }, [companyID, mod, kind, year]);

  const typed = value.no.trim();
  const run = next && typed !== next.number ? runningNumber(typed, next.lead) : null;
  const ahead = next !== null && run !== null && run >= next.next;
  return (
    <div className="fld ar-f">
      <span>{m(`no.${kind}`)}</span>
      <input value={value.no} onChange={(e) => onChange({ ...value, no: e.target.value })} placeholder={next?.number || m('autoNo')}
        aria-label={m(`no.${kind}`)} autoComplete="off" {...NO_AUTOFILL} />
      {ahead && (
        <Checkbox checked={value.goOn} onChange={(goOn) => onChange({ ...value, goOn })}
          label={m('goOnFrom').replace('{no}', formatNumber(next.lead, run + 1, next.digits))} />
      )}
    </div>
  );
}
