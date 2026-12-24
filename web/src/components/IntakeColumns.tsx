import { useMemo, useState } from 'react';
import { useLang, type TKey } from '../lib/i18n';
import { DATE_FORMATS, type CsvLayout } from '../lib/intake';

const KINDS = ['none', 'date', 'text', 'amount', 'out', 'in', 'balance', 'cheque'] as const;
type Kind = (typeof KINDS)[number];

const kindOf = (l: CsvLayout | null, i: number): Kind => {
  if (!l) return 'none';
  if (l.text?.includes(i)) return 'text';
  return (['date', 'amount', 'out', 'in', 'balance', 'cheque'] as const).find((k) => l[k] === i) ?? 'none';
};

/** Asks what each column of a CSV file is, over its first rows. */
export default function IntakeColumns({ rows, layout, busy, onSave, onClose }: {
  rows: string[][];
  layout: CsvLayout | null;
  busy: boolean;
  onSave: (l: CsvLayout) => void;
  onClose?: () => void;
}) {
  const { t } = useLang();
  const width = useMemo(() => rows.reduce((n, r) => Math.max(n, r.length), 0), [rows]);
  const [kinds, setKinds] = useState<Kind[]>(() => Array.from({ length: width }, (_, i) => kindOf(layout, i)));
  const [first, setFirst] = useState(Math.min(Math.max(layout?.first_row ?? 1, 0), Math.max(rows.length - 1, 0)));
  const [format, setFormat] = useState(layout?.date_format || DATE_FORMATS[0]);
  const [flip, setFlip] = useState(!!layout?.flip);
  const at = (k: Kind) => kinds.indexOf(k);
  // One column of each kind; only a description may have several.
  const pick = (i: number, k: Kind) => setKinds((x) => x.map((y, n) => (n === i ? k : k !== 'none' && k !== 'text' && y === k ? 'none' : y)));
  const ok = at('date') >= 0 && at('text') >= 0 && (at('amount') >= 0 || (at('out') >= 0 && at('in') >= 0));
  return (
    <section className="card ik-columns">
      <h2>{t('intake.columnsTitle')}</h2>
      <p className="muted">{t('intake.columnsHint')}</p>
      <div className="ik-scroll">
        <table className="report">
          <thead>
            <tr>
              {kinds.map((k, i) => (
                <th key={i}>
                  <select value={k} aria-label={`${t('intake.columnsTitle')} ${i + 1}`} className={k === 'none' ? 'muted' : ''} onChange={(e) => pick(i, e.target.value as Kind)}>
                    {KINDS.map((x) => <option key={x} value={x}>{t(`intake.col.${x}` as TKey)}</option>)}
                  </select>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, n) => (
              <tr key={n} className={n < first ? 'ik-before' : n === first ? 'ik-first' : ''} onClick={() => setFirst(n)}>
                {kinds.map((_, i) => <td key={i}>{r[i] ?? ''}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="ik-buttons">
        <label>{t('intake.dateFormat')}
          <select value={format} onChange={(e) => setFormat(e.target.value)}>{DATE_FORMATS.map((f) => <option key={f}>{f}</option>)}</select>
        </label>
        {at('amount') >= 0 && <label className="ik-check"><input type="checkbox" checked={flip} onChange={(e) => setFlip(e.target.checked)} /> {t('intake.flip')}</label>}
        <div className="grow" />
        {onClose && <button type="button" className="ghost" onClick={onClose}>{t('intake.close')}</button>}
        <button type="button" className="primary" disabled={busy || !ok} onClick={() => onSave({
          delimiter: layout?.delimiter || ',', first_row: first, date: at('date'), date_format: format,
          text: kinds.flatMap((k, i) => (k === 'text' ? [i] : [])), amount: at('amount'), out: at('out'), in: at('in'),
          balance: at('balance'), cheque: at('cheque'), flip, set: true,
        })}>{t('intake.readFile')}</button>
      </div>
    </section>
  );
}
