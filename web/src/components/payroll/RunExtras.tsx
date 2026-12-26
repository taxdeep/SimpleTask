import { useRef, useState, type ClipboardEvent, type KeyboardEvent } from 'react';
import { Plus, X } from 'lucide-react';
import { centsText, evalAmount, toCents } from '../../lib/calc';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import { datesBetween, isBad, isEmployee } from '../../lib/payroll';
import type { Deduction, DeductionType, PayLine, PayRun } from '../../lib/types';
import { Badge } from '../../ui';

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));

/** Enter and the arrow keys move up and down a column, like a spreadsheet. */
function moveDown(e: KeyboardEvent<HTMLInputElement>, table: HTMLTableElement | null) {
  if (e.key !== 'Enter' && e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
  e.preventDefault();
  const col = e.currentTarget.dataset.col;
  const all = [...(table?.querySelectorAll<HTMLInputElement>(`input[data-col="${col}"]`) ?? [])];
  const to = all[all.indexOf(e.currentTarget) + (e.key === 'ArrowUp' || e.shiftKey ? -1 : 1)];
  to?.focus();
  to?.select();
}

// ── Hours by day ────────────────────────────────────────────────────────────

/** Hours of one line by date, as typed. */
export type DayRow = Record<string, string>;

export function DaysGrid({ run, days, busy, setDays }: {
  run: PayRun;
  days: Record<string, DayRow>;
  busy: boolean;
  setDays: (x: Record<string, DayRow>) => void;
}) {
  const { t, lang } = useLang();
  const [note, setNote] = useState('');
  const table = useRef<HTMLTableElement>(null);
  const draft = run.status === 'draft';
  const lines = (run.lines ?? []).filter((l) => l.pay_type === 'hourly');
  const dates = datesBetween(run.period_start, run.period_end);
  const weekday = (d: string) => new Date(`${d}T00:00:00Z`).toLocaleDateString(lang === 'zh' ? 'zh-CN' : 'en-CA', { weekday: lang === 'zh' ? 'narrow' : 'short', timeZone: 'UTC' });
  const isWeekend = (d: string) => [0, 6].includes(new Date(`${d}T00:00:00Z`).getUTCDay());
  const isSunday = (d: string) => new Date(`${d}T00:00:00Z`).getUTCDay() === 0;
  const cls = (d: string) => `num${isWeekend(d) ? ' weekend' : ''}${isSunday(d) ? ' week-start' : ''}`;
  const sum = (l: PayLine) => dates.reduce((a, d) => a + (evalAmount(days[l.id]?.[d] ?? '') ?? 0), 0);
  const split = (l: PayLine, type: string) => {
    const e = l.earnings?.find((x) => x.source === 'days' && x.type === type);
    return e ? Number(e.hours) : '';
  };

  /** A block from Excel, from this cell right and down. Rows that start with a name go to that person. */
  function paste(e: ClipboardEvent, l: PayLine, date: string) {
    const text = e.clipboardData.getData('text').replace(/\r/g, '').replace(/\n+$/, '');
    if (!/[\n\t]/.test(text)) return;
    e.preventDefault();
    const at = dates.indexOf(date), from = lines.indexOf(l);
    const next = { ...days };
    const hit = new Set<string>();
    let missed = 0;
    text.split('\n').map((x) => x.split('\t').map((y) => y.trim())).forEach((row, i) => {
      const words = (s: string | undefined) => /[^\d.,\s*+()-]/.test(s ?? '');
      const lead = words(row[1]) ? 2 : words(row[0]) || row.length > dates.length - at ? 1 : 0;
      const who = lead ? lines.find((x) => row.slice(0, lead).some((c) => isEmployee(c, x))) : lines[from + i];
      if (!who) {
        if (row.some(Boolean)) missed++;
        return;
      }
      const cells = { ...next[who.id] };
      row.slice(lead).forEach((v, k) => { if (dates[at + k] && !isBad(v)) cells[dates[at + k]] = Number(v) === 0 ? '' : v; });
      next[who.id] = cells;
      hit.add(who.id);
    });
    setDays(next);
    setNote(t('payroll.pasted').replace('{n}', String(hit.size)) + (missed ? ` ${t('payroll.pasteMissed').replace('{n}', String(missed))}` : ''));
  }

  if (!lines.length) return <p className="muted">{t('payroll.daysNone')}</p>;
  return (
    <>
      {note && <p className="muted small" role="status">{note}</p>}
      <div className="pr-scroll">
        <table className="report pr-days" ref={table}>
          <thead>
            <tr>
              <th>{t('payroll.employee')}</th>
              <th className="num">{t('payroll.total')}</th><th className="num">{t('payroll.daysRegular')}</th><th className="num">×1.5</th><th className="num">×2</th>
              {dates.map((d) => <th key={d} className={cls(d)} title={d}>{weekday(d)}<br />{Number(d.slice(8))}</th>)}
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => {
              const total = sum(l);
              return (
                <tr key={l.id}>
                  <td><b>{l.employee_name}</b> <span className="muted small">{l.employee_no}</span></td>
                  <td className="num"><b>{total ? Number(total.toFixed(2)) : ''}</b></td>
                  {['regular', 'overtime', 'doubletime'].map((x) => <td key={x} className="num muted">{split(l, x)}</td>)}
                  {dates.map((d) => {
                    const v = days[l.id]?.[d] ?? '';
                    const bad = isBad(v) || (evalAmount(v) ?? 0) > 24;
                    return (
                      <td key={d} className={cls(d)}>
                        <input className={`num${bad ? ' bad' : ''}`} data-col={d} value={v} inputMode="decimal" disabled={busy || !draft} aria-label={`${l.employee_name} ${d}`}
                          onChange={(e) => setDays({ ...days, [l.id]: { ...days[l.id], [d]: e.target.value } })}
                          onBlur={() => {
                            const n = evalAmount(v);
                            if (n !== null && n >= 0 && v !== (n ? String(Number(n.toFixed(2))) : '')) setDays({ ...days, [l.id]: { ...days[l.id], [d]: n ? String(Number(n.toFixed(2))) : '' } });
                          }}
                          onFocus={(e) => e.target.select()} onPaste={(e) => paste(e, l, d)} onKeyDown={(e) => moveDown(e, table.current)} />
                      </td>
                    );
                  })}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="muted small">{t('payroll.daysHint')}</p>
    </>
  );
}

// ── Other deductions ────────────────────────────────────────────────────────

export interface DeductionRow extends Deduction { key: number }

export function DeductionsGrid({ run, types, rows, busy, setRows, newRow, onReset }: {
  run: PayRun;
  types: DeductionType[];
  rows: Record<string, DeductionRow[]>;
  busy: boolean;
  setRows: (lineID: string, rows: DeductionRow[]) => void;
  newRow: (type: string) => DeductionRow;
  /** Back to the employees' own recurring deductions. */
  onReset: (lineIDs: string[]) => void;
}) {
  const { t } = useLang();
  const table = useRef<HTMLTableElement>(null);
  const draft = run.status === 'draft';
  const lines = run.lines ?? [];
  const label = (code: string) => t(`payroll.dt.${code}` as TKey);
  const patch = (l: PayLine, key: number, x: Partial<DeductionRow>) => setRows(l.id, (rows[l.id] ?? []).map((r) => (r.key === key ? { ...r, ...x } : r)));
  const cents = (id: string) => (rows[id] ?? []).reduce((a, r) => a + toCents(r.amount), 0);
  const short = (r: DeductionRow) => toUnits(r.wanted) > toUnits(r.amount);
  return (
    <>
      {draft && (
        <div className="pr-tools">
          <button className="ghost act" type="button" disabled={busy || !lines.length} onClick={() => onReset(lines.map((l) => l.id))}>{t('payroll.dedReset')}</button>
          <span className="muted small">{t('payroll.dedResetHint')}</span>
        </div>
      )}
      <div className="pr-scroll">
        <table className="report pr-entry" ref={table}>
          <thead>
            <tr>
              <th>{t('payroll.employee')}</th><th>{t('payroll.dedType')}</th><th className="num">{t('payroll.amount')}</th>
              <th>{t('payroll.memo')}</th><th className="num">{t('payroll.total')}</th>{draft && <th />}
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => {
              const rs = rows[l.id] ?? [];
              const list: (DeductionRow | null)[] = rs.length ? rs : [null];
              return list.map((r, i) => (
                <tr key={r?.key ?? `${l.id}-none`} className={i === 0 ? 'pr-first' : 'pr-more'}>
                  <td>{i === 0 && <><b>{l.employee_name}</b> <span className="muted small">{l.employee_no}</span></>}</td>
                  {r === null ? <td colSpan={3} className="muted">{t('payroll.dedNone')}</td> : (
                    <>
                      <td>
                        {draft && !r.recurring_id ? (
                          <select value={r.type} disabled={busy} aria-label={`${l.employee_name} ${t('payroll.dedType')}`} onChange={(e) => patch(l, r.key, { type: e.target.value })}>
                            {types.map((x) => <option key={x.code} value={x.code}>{label(x.code)}</option>)}
                          </select>
                        ) : <>{label(r.type)} {r.auto && draft && <Badge tone="neutral">{t('payroll.auto')}</Badge>}</>}
                        <span className="muted pr-hint">
                          {t(types.find((x) => x.code === r.type)?.pre_tax ? 'payroll.dedPreTax' : r.type === 'advance' ? 'payroll.dedAdvance' : 'payroll.dedAfterTax')}
                        </span>
                      </td>
                      <td className="num">
                        {draft ? (
                          <input className={`num${isBad(r.amount) ? ' bad' : ''}`} data-col="amount" value={r.amount} inputMode="decimal" disabled={busy} aria-label={`${l.employee_name} ${label(r.type)} ${t('payroll.amount')}`}
                            onChange={(e) => patch(l, r.key, { amount: e.target.value, wanted: e.target.value, auto: false })}
                            onBlur={() => { if (r.amount.trim() && !isBad(r.amount) && centsText(toCents(r.amount)) !== r.amount) patch(l, r.key, { amount: centsText(toCents(r.amount)) }); }}
                            onFocus={(e) => e.target.select()} onKeyDown={(e) => moveDown(e, table.current)} />
                        ) : fmt(r.amount)}
                        {short(r) && <span className="pr-hint neg">{t('payroll.dedShort').replace('{n}', fmt(r.wanted))}</span>}
                      </td>
                      <td>{draft ? (
                        <input className="pr-memo" value={r.memo} maxLength={200} disabled={busy || r.auto} aria-label={`${l.employee_name} ${t('payroll.memo')}`}
                          onChange={(e) => patch(l, r.key, { memo: e.target.value })} />
                      ) : r.memo}</td>
                    </>
                  )}
                  <td className="num">{i === 0 && cents(l.id) > 0 && <b>{fmtUnits(BigInt(cents(l.id)) * 100n)}</b>}</td>
                  {draft && (
                    <td className="pr-row-actions">
                      {r && <button className="ghost" type="button" disabled={busy} title={t('payroll.removeDed')} aria-label={`${l.employee_name} ${t('payroll.removeDed')}`}
                        onClick={() => setRows(l.id, rs.filter((x) => x.key !== r.key))}><X size={14} /></button>}
                      {i === list.length - 1 && <button className="ghost primary" type="button" disabled={busy} title={t('payroll.addDed')} aria-label={`${l.employee_name} ${t('payroll.addDed')}`}
                        onClick={() => setRows(l.id, [...rs, newRow(types[0].code)])}><Plus size={14} /></button>}
                    </td>
                  )}
                </tr>
              ));
            })}
          </tbody>
        </table>
      </div>
      {draft && <p className="muted small">{t('payroll.dedHint')}</p>}
    </>
  );
}
