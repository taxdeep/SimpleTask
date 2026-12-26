import { useEffect, useState } from 'react';
import { ArrowLeft, Check, Plus, Printer, X } from 'lucide-react';
import { getT4Comparison, saveT4Comparison } from '../../lib/api';
import { newTab, useLeaveGuard } from '../../lib/leaveGuard';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import type { T4Comparison, T4Return, T4Slip, T4Totals } from '../../lib/types';
import { confirm } from '../../ui/confirm';
import type { Say } from './EmployeesTab';

/** The lines of the T4 Summary, in the order of the CRA's form. */
const LINES: [string, keyof T4Totals][] = [['88', 'slips'], ['14', 'income'], ['20', 'rpp'], ['52', 'pension_adj'], ['16', 'cpp'], ['16A', 'cpp2'],
  ['27', 'employer_cpp'], ['27A', 'employer_cpp2'], ['18', 'ei'], ['19', 'employer_ei'], ['22', 'tax'], ['80', 'total'], ['82', 'remitted']];
const BOXES: [string, keyof T4Slip][] = [['14', 'income'], ['16', 'cpp'], ['16A', 'cpp2'], ['18', 'ei'], ['22', 'tax'], ['24', 'insurable'], ['26', 'pensionable'],
  ['20', 'rpp'], ['44', 'union_dues'], ['46', 'donations'], ['52', 'pension_adj']];
/** Shown even when empty; the rest appear when either side has an amount. */
const ALWAYS = 7;

/** What was typed, kept as text; '' = not typed, so not compared. */
type Typed = Record<string, string>;
const AMOUNT = /^-?\d{1,12}(\.\d{0,2})?$/;
const tidy = (s: string) => s.replace(/[\s,$]/g, '');
const bad = (box: string, v: string) => v !== '' && !(box === '88' ? /^\d{1,6}$/ : AMOUNT).test(tidy(v));
/** undefined = nothing (valid) to compare with. */
const diff = (box: string, ours: bigint, v: string | undefined) => (!v || bad(box, v) ? undefined : ours - toUnits(tidy(v)));
const money = (box: string) => (s: string) => (box === '88' ? s : fmtUnits(toUnits(s)).replace(/,/g, ''));
const shown = (m: Record<string, string>): Typed => Object.fromEntries(Object.entries(m).map(([k, v]) => [k, money(k)(v)]));
const typedOnly = (m: Typed) => Object.fromEntries(Object.entries(m).filter(([, v]) => tidy(v) !== '').map(([k, v]) => [k, tidy(v)]));

interface Row { key: string; employee_id: string; province: string; name: string; slip?: T4Slip }

/** The T4 Summary line by line, and every slip, beside another system's figures. */
export default function T4Compare({ companyID, r, say, onBack }: { companyID: string; r: T4Return; say: Say; onBack: () => void }) {
  const { t } = useLang();
  const [saved, setSaved] = useState<T4Comparison | null>(null);
  const [source, setSource] = useState('');
  const [summary, setSummary] = useState<Typed>({});
  const [slips, setSlips] = useState<Record<string, Typed>>({});
  const [added, setAdded] = useState<string[]>([]);
  const [dirty, setDirty] = useState(false);
  useLeaveGuard(dirty, newTab);
  const [busy, setBusy] = useState(false);

  function load(c: T4Comparison) {
    setSaved(c);
    setSource(c.source);
    setSummary(shown(c.summary));
    setSlips(Object.fromEntries(c.slips.map((x) => [`${x.employee_id}/${x.province}`, shown(x.boxes)])));
    setDirty(false);
  }
  useEffect(() => {
    getT4Comparison(companyID, r.year).then(load).catch(say.error);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, r.year]);
  if (!saved) return <section className="card"><p className="muted">{t('common.loading')}</p></section>;

  const rows: Row[] = r.slips.filter((s) => s.status !== 'removed')
    .map((s) => ({ key: `${s.employee_id}/${s.province}`, employee_id: s.employee_id, province: s.province, name: `${s.last_name}, ${s.first_name}`, slip: s }));
  // Typed in before, but there is no such slip here (any more).
  for (const x of saved.slips) {
    const key = `${x.employee_id}/${x.province}`;
    if (!rows.some((y) => y.key === key) && slips[key]) rows.push({ key, employee_id: x.employee_id, province: x.province, name: x.name });
  }
  const ours = (s: T4Slip | undefined, box: string): bigint => {
    if (!s) return 0n;
    const f = BOXES.find((b) => b[0] === box);
    return toUnits(f ? String(s[f[1]]) : s.other.find((o) => o.code === box)?.amount);
  };
  const codes = [...BOXES.slice(ALWAYS).map((b) => b[0]), ...r.boxes.filter((b) => !BOXES.some((x) => x[0] === b))];
  const extra = codes.filter((b) => added.includes(b) || rows.some((x) => ours(x.slip, b) !== 0n || slips[x.key]?.[b]));
  const boxes = [...BOXES.slice(0, ALWAYS).map((b) => b[0]), ...extra];
  const line = (k: keyof T4Totals) => toUnits(String(r.totals[k]));

  // Every figure on the page: same, different, or not typed in though there is an amount here.
  const cells = [...LINES.map(([box, k]) => ({ box, us: line(k), v: summary[box] })),
    ...rows.flatMap((x) => boxes.map((box) => ({ box, us: ours(x.slip, box), v: slips[x.key]?.[box] })))];
  const count = { same: 0, different: 0, open: 0, bad: 0 };
  for (const c of cells) {
    const d = diff(c.box, c.us, c.v);
    if (c.v && bad(c.box, c.v)) count.bad += 1;
    else if (d === undefined) count.open += c.us !== 0n ? 1 : 0;
    else if (d === 0n) count.same += 1;
    else count.different += 1;
  }
  const started = count.same + count.different + count.bad > 0;
  const shownDiff = (box: string, d: bigint) => (box === '88' ? fmtUnits(d, 0) : fmtUnits(d));

  async function save() {
    setBusy(true);
    try {
      load(await saveT4Comparison(companyID, r.year, {
        ...saved!, source, summary: typedOnly(summary),
        slips: rows.map((x) => ({ employee_id: x.employee_id, province: x.province, name: x.name, boxes: typedOnly(slips[x.key] ?? {}) })),
      }));
      say.ok(t('payroll.saved') + ' ✓');
    } catch (e) {
      say.error(e);
    } finally {
      setBusy(false);
    }
  }
  const edit = (fn: () => void) => { fn(); setDirty(true); };
  const cell = (box: string, us: bigint, v: string | undefined, label: string, set: (v: string) => void) => {
    const d = diff(box, us, v);
    return (
      <input className={`num ${v && bad(box, v) ? 'bad' : d === undefined ? '' : d === 0n ? 'same' : 'different'}`} inputMode="decimal" value={v ?? ''} aria-label={label}
        aria-invalid={!!v && bad(box, v)} onChange={(e) => edit(() => set(e.target.value))}
        onBlur={(e) => { const x = e.target.value; if (x && !bad(box, x)) set(money(box)(tidy(x))); }} />
    );
  };
  const owed = line('total') - line('remitted');

  return (
    <div className={started ? 't4-compare' : 't4-compare alone'}>
      <section className="card">
        <div className="pr-bar no-print">
          <button className="ghost act" type="button" onClick={async () => {
            if (!dirty || await confirm({ title: t('roe.leave'), confirmLabel: t('roe.leaveYes'), danger: true })) onBack();
          }}><ArrowLeft size={14} /> {t('common.back')}</button>
          <div className="grow" />
          <button className="ghost act" type="button" onClick={() => window.print()}><Printer size={14} /> {t('report.print')}</button>
          <button className="primary" type="button" disabled={busy || !dirty || count.bad > 0} onClick={save}>{t('common.save')}</button>
        </div>
        <h2>{t('t4c.title')} · {r.year}</h2>
        <p className="muted">{r.employer}</p>
        <div className="form-row no-print">
          <label>{t('t4c.source')}<input className="w-180" value={source} maxLength={40} onChange={(e) => edit(() => setSource(e.target.value))} /></label>
        </div>
        <p className="muted small no-print">{t('t4c.hint')}</p>
        <p className="t4c-count" role="status">
          {started ? (
            <>
              <span className="badge-ok">{t('t4c.same').replace('{n}', String(count.same))}</span>{' '}
              <span className={count.different ? 'badge-bad' : 'badge-muted'}>{t('t4c.different').replace('{n}', String(count.different))}</span>{' '}
              <span className="badge-muted">{t('t4c.open').replace('{n}', String(count.open))}</span>
              {count.bad > 0 && <> <span className="badge-bad">{t('t4c.bad').replace('{n}', String(count.bad))}</span></>}
            </>
          ) : <span className="badge-muted no-print">{t('t4c.start')}</span>}
        </p>
        <table className="report t4c-summary">
          <thead><tr><th>{t('t4c.line')}</th><th>{t('t4c.item')}</th><th className="num">Citus</th><th className="num theirs">{source}</th><th className="num theirs">{t('t4c.diff')}</th></tr></thead>
          <tbody>
            {LINES.map(([box, k]) => {
              const us = line(k);
              const d = diff(box, us, summary[box]);
              return (
                <tr key={box} className={box === '80' ? 'report-total' : undefined}>
                  <td>{box}</td><td>{t(`t4c.line.${box}` as TKey)}</td><td className="num">{box === '88' ? r.totals.slips : fmtUnits(us)}</td>
                  <td className="num theirs">{cell(box, us, summary[box], `${source} ${box}`, (v) => setSummary((m) => ({ ...m, [box]: v })))}</td>
                  <td className="num theirs"><Diff box={box} d={d} text={shownDiff} /></td>
                </tr>
              );
            })}
            <tr className="report-total"><td>{owed < 0n ? '84' : '86'}</td><td>{t(owed < 0n ? 't4c.line.84' : 't4c.line.86')}</td><td className="num">{fmtUnits(owed < 0n ? -owed : owed)}</td><td className="theirs" /><td className="theirs" /></tr>
          </tbody>
        </table>
        <p className="muted small">{t('t4c.note')}</p>
      </section>

      <section className="card list-card">
        <div className="ops-head">
          <h2>{t('t4c.slips')}</h2>
          <label className="no-print t4c-add"><Plus size={14} aria-hidden />
            <select value="" aria-label={t('t4c.addBox')} onChange={(e) => setAdded([...added, e.target.value])}>
              <option value="" disabled>{t('t4c.addBox')}</option>
              {codes.filter((b) => !extra.includes(b)).map((b) => <option key={b} value={b}>{b} · {t(`t4.box.${b}` as TKey)}</option>)}
            </select>
          </label>
        </div>
        {rows.length === 0 && <p className="muted">{t('t4.empty')}</p>}
        <div className="pr-scroll">
          <table className="report t4c-slips">
            <thead><tr><th className="who">{t('payroll.employee')}</th><th className="whose" />{boxes.map((b) => <th key={b} className="num">{b}<span className="pr-hint muted">{t(`t4.box.${b}` as TKey)}</span></th>)}</tr></thead>
            {rows.map((x) => {
              const mine = slips[x.key] ?? {};
              const ds = boxes.map((b) => diff(b, ours(x.slip, b), mine[b]));
              const off = ds.filter((d) => d !== undefined && d !== 0n).length;
              const missing = boxes.some((b, i) => ds[i] === undefined && ours(x.slip, b) !== 0n);
              return (
                <tbody key={x.key}>
                  <tr>
                    <td rowSpan={3} className="who">
                      <b>{x.name}</b><span className="pr-hint muted">{x.slip?.employee_no} {x.province}</span>
                      {!x.slip && <span className="badge-bad">{t('t4c.noSlip')}</span>}
                      {!x.slip && <button className="ghost no-print" type="button" title={t('t4c.remove')} aria-label={`${t('t4c.remove')} ${x.name}`} onClick={() => edit(() => setSlips(({ [x.key]: _, ...rest }) => rest))}><X size={14} /></button>}
                      {x.slip && off === 0 && !missing && <span className="badge-ok"><Check size={12} aria-hidden /> {t('t4c.agree')}</span>}
                    </td>
                    <td className="muted whose">Citus</td>{boxes.map((b) => <td key={b} className="num">{fmtUnits(ours(x.slip, b))}</td>)}
                  </tr>
                  <tr className="theirs"><td className="muted whose">{source}</td>{boxes.map((b) => (
                    <td key={b} className="num">{cell(b, ours(x.slip, b), mine[b], `${source} ${x.name} ${x.province} ${b}`, (v) => setSlips((m) => ({ ...m, [x.key]: { ...m[x.key], [b]: v } })))}</td>
                  ))}</tr>
                  <tr className="theirs"><td className="muted whose">{t('t4c.diff')}</td>{boxes.map((b, i) => <td key={b} className="num"><Diff box={b} d={ds[i]} text={shownDiff} /></td>)}</tr>
                </tbody>
              );
            })}
          </table>
        </div>
        {r.no_slip.length > 0 && <p className="muted small">{t('t4.noSlip').replace('{n}', r.no_slip.join(', '))}</p>}
        <p className="muted small no-print">{t('t4c.causes')}</p>
      </section>
    </div>
  );
}

/** Citus less the other system. */
function Diff({ box, d, text }: { box: string; d: bigint | undefined; text: (box: string, d: bigint) => string }) {
  const { t } = useLang();
  if (d === undefined) return null;
  if (d === 0n) return <span className="t4c-same"><Check size={14} aria-label={t('t4c.agree')} /></span>;
  return <b className="t4c-diff">{d > 0n ? '+' : ''}{text(box, d)}</b>;
}
