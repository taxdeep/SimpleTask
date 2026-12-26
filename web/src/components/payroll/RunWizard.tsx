import { useEffect, useMemo, useRef, useState, type ClipboardEvent, type KeyboardEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft, Check, Plus, Printer, X } from 'lucide-react';
import {
  addPayRunEmployee, deletePayRun, finalizePayRun, getPayRun, isConflict, listEmployees, payRunAction, removePayLine, setPayDays, setPayDeductions, setPayEarnings, setPayments,
  RequestError,
} from '../../lib/api';
import { centsText, evalAmount, roundCents, toCents } from '../../lib/calc';
import { useLang, type TKey } from '../../lib/i18n';
import { useLeaveGuard } from '../../lib/leaveGuard';
import { nextCheque, useChequeBooks, type ChequeBook } from '../../lib/cheques';
import { fmtUnits, toUnits } from '../../lib/money';
import { chequeNumbers, isBad, isEmployee } from '../../lib/payroll';
import type { DeductionType, Earning, EarningType, Employee, PayLine, PaymentMethod, PayRun } from '../../lib/types';
import { Badge, confirm } from '../../ui';
import EditConflict from '../EditConflict';
import PayStubs from './PayStubs';
import { DaysGrid, DeductionsGrid, type DayRow, type DeductionRow } from './RunExtras';

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));
const fmtCents = (c: number) => fmtUnits(BigInt(c) * 100n);

export const STEPS = ['entry', 'review', 'pay', 'done'] as const;
export type Step = (typeof STEPS)[number] | 'stubs';

type Field = 'hours' | 'rate' | 'amount';
interface Row extends Earning { key: number }

let nextKey = 1;
const DECIMALS: Record<Field, number> = { hours: 5, rate: 4, amount: 2 };
/** "21.66667", "0.00" → what an input shows: no trailing zeros for hours, blank for zero. */
const show = (s: string, f: Field) => (Number(s) === 0 ? '' : f === 'hours' ? String(Number(s)) : f === 'amount' ? Number(s).toFixed(2) : s);
const toRows = (es: Earning[] | undefined): Row[] =>
  (es ?? []).map((e) => ({ ...e, key: nextKey++, hours: show(e.hours, 'hours'), rate: show(e.rate, 'rate'), amount: show(e.amount, 'amount') }));
/** With a rate the amount is hours × rate, as on the server. */
const rowCents = (r: Row) => {
  const rate = evalAmount(r.rate) ?? 0;
  return rate > 0 ? roundCents((evalAmount(r.hours) ?? 0) * rate * 100) : toCents(r.amount);
};

/** What the first step shows: the earnings, hours by day, or the other deductions. */
type View = 'earnings' | 'days' | 'deductions';

const LINE_CLEAN = { earnings: new Set<string>(), days: new Set<string>(), deductions: new Set<string>() };

interface Props {
  companyID: string;
  runID: string;
  runs: PayRun[];
  types: EarningType[];
  deductionTypes: DeductionType[];
  step: Step | '';
  setStep: (s: Step) => void;
  onClose: () => void;
  /** The run changed on the server: refresh the list behind. */
  onChanged: () => void;
  onError: (e: unknown) => void;
  clearMsgs: () => void;
}

/**
 * One pay run as steps: enter earnings → review → payment → done. Earnings
 * and payments are edited locally and saved when moving on; every deduction
 * comes back from the server.
 */
export default function RunWizard(p: Props) {
  const { companyID, runID, runs, types, deductionTypes, setStep, onError } = p;
  const { t } = useLang();
  const [run, setRun] = useState<PayRun | null>(null);
  const [rows, setRows] = useState<Record<string, Row[]>>({});
  const [days, setDays] = useState<Record<string, DayRow>>({});
  const [deds, setDeds] = useState<Record<string, DeductionRow[]>>({});
  // The lines changed since the last save, by what was changed.
  const [dirty, setDirty] = useState<Record<View, Set<string>>>(LINE_CLEAN);
  const [view, setView] = useState<View>('earnings');
  const [pays, setPays] = useState<Record<string, { method: PaymentMethod; ref: string }>>({});
  const [paysDirty, setPaysDirty] = useState(false);
  /** The account chosen here for the cheques; null: as saved. */
  const [chequePick, setChequePick] = useState<string | null>(null);
  const { books, reload: reloadBooks } = useChequeBooks(companyID);
  const [busy, setBusy] = useState(false);
  /** Somebody else changed the run while something was typed here. */
  const [conflict, setConflict] = useState(false);
  /** The run as the server last gave it: every change says which version it started from. */
  const now = useRef<PayRun | null>(null);
  const version = () => now.current?.version ?? 0;

  const linesDirty = dirty.earnings.size + dirty.days.size + dirty.deductions.size > 0;
  const touch = (what: View, ids: string[]) => setDirty((d) => ({ ...d, [what]: new Set([...d[what], ...ids]) }));

  const release = useLeaveGuard(linesDirty || paysDirty, (a, b) => {
    const q = (l: { search: string }, k: string) => new URLSearchParams(l.search).get(k) ?? '';
    return a.pathname !== b.pathname || q(a, 'run') !== q(b, 'run') || q(a, 'tab') !== q(b, 'tab');
  });

  function load(r: PayRun) {
    now.current = r;
    setConflict(false);
    setRun(r);
    setRows(Object.fromEntries((r.lines ?? []).map((l) => [l.id, toRows(l.earnings)])));
    setDays(Object.fromEntries((r.lines ?? []).map((l) => [l.id, Object.fromEntries((l.days ?? []).map((d) => [d.date, String(Number(d.hours))]))])));
    setDeds(Object.fromEntries((r.lines ?? []).map((l) => [l.id, (l.deductions ?? []).map((d) => ({ ...d, key: nextKey++, amount: Number(d.amount).toFixed(2) }))])));
    setPays(Object.fromEntries((r.lines ?? []).map((l) => [l.id, { method: l.payment_method, ref: l.payment_ref }])));
    setDirty(LINE_CLEAN);
    setPaysDirty(false);
    setChequePick(null);
  }

  useEffect(() => {
    let live = true;
    setRun(null);
    getPayRun(companyID, runID)
      .then((r) => { if (live) load(r); })
      .catch((e) => { if (live) { onError(e); p.onClose(); } });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, runID]);

  if (!run) return <section className="card muted">{t('common.loading')}</section>;
  if (run.status === 'void') {
    return (
      <section className="card list-card pay-run">
        <div className="pr-bar">
          <button className="ghost act" type="button" onClick={p.onClose}><ArrowLeft size={14} /> {t('payroll.runs')}</button>
          <h2>{run.run_no} <span className="muted small">{t('payroll.payDate')} {run.pay_date} · {run.period_start} – {run.period_end}</span></h2>
          <Badge tone="neutral">{t('payroll.status.void')}</Badge>
        </div>
        <p className="muted">{t('payroll.voidNote')}</p>
      </section>
    );
  }
  const draft = run.status === 'draft';
  let step: Step = p.step || (draft ? 'entry' : 'done');
  if (draft && (step === 'done' || step === 'stubs')) step = 'entry';
  const lines = run.lines ?? [];
  // A run without numbers yet starts on the only bank account there is.
  const banks = books.filter((b) => b.is_active);
  const chequeAccount = chequePick ?? (run.cheque_account
    || (banks.length === 1 && !lines.some((l) => l.payment_method === 'cheque' && l.payment_ref) ? banks[0].account : ''));

  /** Save what was typed; false when it could not be. */
  async function save(): Promise<boolean> {
    if (!linesDirty && !paysDirty) return true;
    if ([...dirty.earnings].some((id) => rows[id]?.some((r) => isBad(r.hours) || isBad(r.rate) || isBad(r.amount)))
      || [...dirty.days].some((id) => Object.values(days[id] ?? {}).some(isBad))
      || [...dirty.deductions].some((id) => deds[id]?.some((r) => isBad(r.amount)))) {
      onError(new Error(t('payroll.badNumber')));
      return false;
    }
    try {
      let r: PayRun | null = null;
      if (dirty.earnings.size > 0) {
        r = now.current = await setPayEarnings(companyID, runID, version(), [...dirty.earnings].map((id) => ({
          line_id: id,
          // A row left blank is dropped; blank regular pay stays, ready for its
          // hours. Computed rows come back from the server.
          earnings: (rows[id] ?? []).filter((x) => !x.source && (x.type === 'regular' || rowCents(x) > 0 || (evalAmount(x.hours) ?? 0) > 0)).map((x) => {
            const hourly = types.find((y) => y.code === x.type)?.hourly;
            const num = (f: Field) => String(Number((evalAmount(x[f]) ?? 0).toFixed(DECIMALS[f])));
            return { type: x.type, hours: hourly ? num('hours') : '0', rate: hourly ? num('rate') : '0', amount: num('amount'), memo: x.memo, source: '' as const };
          }),
        })));
      }
      if (dirty.days.size > 0) {
        r = now.current = await setPayDays(companyID, runID, version(), [...dirty.days].map((id) => ({
          line_id: id,
          days: Object.entries(days[id] ?? {}).map(([date, h]) => ({ date, hours: String(Number((evalAmount(h) ?? 0).toFixed(2))) })).filter((d) => d.hours !== '0'),
        })));
      }
      if (dirty.deductions.size > 0) {
        r = now.current = await setPayDeductions(companyID, runID, version(), [...dirty.deductions].map((id) => ({
          line_id: id,
          deductions: (deds[id] ?? []).filter((x) => x.auto || toCents(x.amount) > 0).map((x) => {
            const amount = centsText(toCents(x.amount)) || '0';
            return { type: x.type, amount, wanted: amount, memo: x.memo, recurring_id: x.recurring_id, auto: x.auto };
          }),
        })));
      }
      if (paysDirty) {
        r = now.current = await setPayments(companyID, runID, version(), chequeAccount, Object.entries(pays).map(([line_id, x]) => ({ line_id, method: x.method, ref: x.ref.trim() })));
      }
      if (r) load(r);
      if (paysDirty) reloadBooks();
      p.onChanged();
      return true;
    } catch (e) {
      if (isConflict(e)) setConflict(true);
      else onError(e);
      return false;
    }
  }

  /** After a failed action: it may have been done all the same, so show the run as it is. */
  async function look() {
    try {
      load(await getPayRun(companyID, runID));
    } catch (e) {
      if (!(e instanceof RequestError) || e.status !== 404) return;
      release();
      p.onClose();
    }
    p.onChanged();
  }

  /** Save first, then run a server action that returns the run. */
  async function act(fn?: () => Promise<PayRun>): Promise<boolean> {
    p.clearMsgs();
    setBusy(true);
    let saved = false;
    try {
      saved = await save();
      if (!saved) return false;
      if (fn) {
        load(await fn());
        p.onChanged();
      }
      return true;
    } catch (e) {
      if (saved) await look();
      onError(e);
      return false;
    } finally {
      setBusy(false);
    }
  }
  /** Pay out everything owed to an employee. The balance follows from what was typed, so save first. */
  const payVacation = (id: string) => act(async () => {
    const r = now.current!;
    const l = r.lines!.find((x) => x.id === id)!;
    const typed = (l.earnings ?? []).filter((e) => !e.source);
    const had = typed.filter((e) => e.type === 'vacation_pay').reduce((a, e) => a + toCents(e.amount), 0);
    const owed = toCents(l.vacation_balance) + had;
    if (owed <= 0) return r;
    return setPayEarnings(companyID, runID, r.version, [{ line_id: id, earnings: [
      ...typed.filter((e) => e.type !== 'vacation_pay'),
      { type: 'vacation_pay', hours: '0', rate: '0', amount: centsText(owed), memo: '', source: '' },
    ] }]);
  });
  const go = async (s: Step) => { if (await act()) setStep(s); };

  /** Posts exactly the figures the user has seen; when they are not the run's any more, shows the new ones instead. */
  async function finalize() {
    if (!(await act())) return; // the totals include what was just typed
    const seen = now.current!;
    if (!(await confirm({
      title: t('payroll.finalize'), body: t('payroll.finalizeConfirm'), confirmLabel: t('payroll.finalize'),
      facts: [
        [t('payroll.employees'), String(seen.totals.employees)], [t('payroll.gross'), fmt(seen.totals.gross)],
        [t('payroll.net'), fmt(seen.totals.net)], [t('payroll.remittance'), fmt(seen.totals.remittance)],
      ],
    }))) return;
    setBusy(true);
    try {
      let r: PayRun;
      try {
        r = await finalizePayRun(companyID, runID, seen.version, false);
      } catch (e) {
        if (!(e instanceof RequestError) || e.code !== 'payroll.run.paid_twice') throw e;
        // "Ann Lee (PR-2026-001), Bo Chan (PR-2026-001)"
        const who = [...e.message.matchAll(/([^,:：]+) \(([^()]+)\)(?=,|$)/g)].map((x): [string, string] => [x[1].trim(), x[2]]);
        if (!(await confirm({ title: t('payroll.twiceTitle'), body: t('payroll.twiceBody'), facts: who, confirmLabel: t('payroll.finalizeAnyway'), danger: true }))) return;
        r = await finalizePayRun(companyID, runID, seen.version, true);
      }
      load(r);
      p.onChanged();
      setStep('done');
    } catch (e) {
      if (e instanceof RequestError && e.code === 'payroll.run.changed') {
        await showNew(seen.version).catch(() => {});
        setStep('review');
      } else await look();
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  /** The run somebody else changed, or this one worked out again when what it is based on has changed. */
  async function showNew(seen: number) {
    const r = await getPayRun(companyID, runID);
    load(r.version === seen ? await payRunAction(companyID, runID, 'calculate') : r);
    p.onChanged();
  }

  async function remove() {
    if (!(await confirm({ ...(run?.run_no ? { title: t('payroll.voidConfirm').replace('{no}', run.run_no), body: t('payroll.voidNote'), confirmLabel: t('payroll.voidRun') }
      : { title: t('payroll.deleteConfirm'), confirmLabel: t('payroll.delete') }), danger: true }))) return;
    try {
      await deletePayRun(companyID, runID);
      release();
      p.onChanged();
      p.onClose();
    } catch (e) {
      await look();
      onError(e);
    }
  }

  if (step === 'stubs') {
    return <PayStubs companyID={companyID} runID={runID} onBack={() => setStep('done')} onError={onError} />;
  }

  const at = STEPS.indexOf(step);
  const views = (['earnings', 'days', 'deductions'] as const).filter((v) => v === 'earnings' || (lines.length > 0
    && (v === 'days' ? lines.some((l) => (draft ? l.pay_type === 'hourly' : l.days)) : draft || lines.some((l) => l.deductions))));
  const freqKey = `payroll.freq.${run.pay_frequency}` as TKey;
  return (
    <section className="card list-card pay-run">
      <div className="pr-bar">
        <button className="ghost act" type="button" onClick={p.onClose}><ArrowLeft size={14} /> {t('payroll.runs')}</button>
        <h2>
          {run.run_no && `${run.run_no} · `}{t('payroll.payDate')} {run.pay_date}
          <span className="muted small"> {run.period_start} – {run.period_end} · {t(freqKey)}
            {run.run_type === 'off_cycle' && ` · ${t('payroll.offCycle')}`}{run.memo && ` · ${run.memo}`}</span>
        </h2>
        <Badge tone={draft ? 'neutral' : 'success'}>{t(`payroll.status.${run.status}` as TKey)}</Badge>
        <div className="grow" />
        {draft && <button className="ghost danger" type="button" disabled={busy} onClick={remove}>{t(run.run_no ? 'payroll.voidRun' : 'payroll.delete')}</button>}
      </div>
      <ol className="pr-steps">
        {STEPS.map((s, i) => (
          <li key={s} className={s === step ? 'active' : i < at || !draft ? 'past' : ''}>
            <button type="button" disabled={busy || (draft && (s === 'done' || lines.length === 0 && i > 0))}
              aria-current={s === step ? 'step' : undefined} onClick={() => s !== step && go(s)}>
              <i>{i < at || (!draft && s !== step) ? <Check size={14} /> : i + 1}</i> {t(`payroll.step.${s}` as TKey)}
            </button>
          </li>
        ))}
      </ol>

      {conflict && <EditConflict onLoad={look} />}

      {step === 'entry' && views.length > 1 && (
        <div className="pr-views" role="tablist">
          {views.map((v) => (
            <button key={v} type="button" role="tab" aria-selected={v === view} className={v === view ? 'active' : ''} disabled={busy}
              onClick={async () => { if (v !== view && await act()) setView(v); }}>{t(`payroll.view.${v}` as TKey)}</button>
          ))}
        </div>
      )}
      {step === 'entry' && view === 'days' && (
        <DaysGrid run={run} days={days} busy={busy} setDays={(x) => {
          touch('days', Object.keys(x).filter((id) => x[id] !== days[id]));
          setDays(x);
        }} />
      )}
      {step === 'entry' && view === 'deductions' && (
        <DeductionsGrid run={run} types={deductionTypes} rows={deds} busy={busy}
          newRow={(type) => ({ key: nextKey++, type, amount: '', wanted: '0', memo: '', recurring_id: '', auto: false })}
          setRows={(id, rs) => { setDeds((m) => ({ ...m, [id]: rs })); touch('deductions', [id]); }}
          onReset={(ids) => act(() => setPayDeductions(companyID, runID, version(), ids.map((id) => ({ line_id: id, reset: true }))))} />
      )}
      {step === 'entry' && view === 'earnings' && (
        <Entry
          payVacation={payVacation}
          companyID={companyID} run={run} types={types} rows={rows} busy={busy} onError={onError}
          setRows={(id, rs) => {
            setRows((m) => ({ ...m, [id]: rs }));
            touch('earnings', [id]);
          }}
          addEmployees={(ids) => act(async () => {
            for (const id of ids) now.current = await addPayRunEmployee(companyID, runID, version(), id);
            return now.current!;
          })}
          removeLine={(id) => act(() => removePayLine(companyID, runID, version(), id))}
        />
      )}
      {step === 'review' && <Review run={run} />}
      {step === 'pay' && (
        <Payments run={run} pays={pays} setPays={(x) => { setPays(x); setPaysDirty(true); }}
          books={banks} account={chequeAccount} setAccount={(a) => { setChequePick(a); setPaysDirty(true); }} />
      )}
      {step === 'done' && <Done run={run} runs={runs} companyID={companyID} onStubs={() => setStep('stubs')} />}

      <div className="entry-actions">
        {at > 0 && step !== 'done' && <button className="ghost" type="button" disabled={busy} onClick={() => go(STEPS[at - 1])}>{t('payroll.prev')}</button>}
        {!draft && step === 'done' && (
          <button className="ghost danger" type="button" disabled={busy}
            onClick={async () => {
              if (await confirm({ title: t('payroll.reopen'), body: t('payroll.reopenConfirm'), confirmLabel: t('payroll.reopen'), danger: true })
                && await act(() => payRunAction(companyID, runID, 'reopen'))) setStep('entry');
            }}>{t('payroll.reopen')}</button>
        )}
        <div className="grow" />
        {(linesDirty || paysDirty) && <span className="muted small">{t('payroll.unsaved')}</span>}
        {(linesDirty || paysDirty) && <button className="ghost primary" type="button" disabled={busy} onClick={() => act()}>{t('common.save')}</button>}
        {step === 'pay' && draft && (
          <button className="primary" type="button" disabled={busy} onClick={finalize}>{t('payroll.finalize')}</button>
        )}
        {step !== 'done' && !(step === 'pay' && draft) && (
          <button className="primary" type="button" disabled={busy || lines.length === 0} onClick={() => go(STEPS[at + 1])}>{t('payroll.next')}</button>
        )}
      </div>
    </section>
  );
}

// ── 1. Enter earnings ───────────────────────────────────────────────────────

function Entry({ companyID, run, types, rows, busy, setRows, addEmployees, removeLine, payVacation, onError }: {
  companyID: string;
  run: PayRun;
  types: EarningType[];
  rows: Record<string, Row[]>;
  busy: boolean;
  setRows: (lineID: string, rows: Row[]) => void;
  addEmployees: (ids: string[]) => void;
  removeLine: (lineID: string) => void;
  payVacation: (lineID: string) => void;
  onError: (e: unknown) => void;
}) {
  const { t } = useLang();
  const draft = run.status === 'draft';
  const lines = run.lines ?? [];
  const offCycle = run.run_type === 'off_cycle';
  const [q, setQ] = useState('');
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [addID, setAddID] = useState('');
  const [bulk, setBulk] = useState(offCycle ? 'bonus' : 'tips');
  const [note, setNote] = useState('');
  const table = useRef<HTMLTableElement>(null);
  const focusKey = useRef(0);

  useEffect(() => {
    if (draft) listEmployees(companyID).then(setEmployees).catch(onError);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, draft]);
  // A row just added takes the focus.
  useEffect(() => {
    if (!focusKey.current) return;
    table.current?.querySelector<HTMLElement>(`tr[data-row="${focusKey.current}"] select`)?.focus();
    focusKey.current = 0;
  }, [rows]);

  const typeOf = (code: string) => types.find((x) => x.code === code);
  const addable = useMemo(
    () => employees.filter((e) => e.status === 'active' && e.pay_frequency === run.pay_frequency && !lines.some((l) => l.employee_id === e.id)),
    [employees, lines, run.pay_frequency],
  );
  const needle = q.trim().toLowerCase();
  const visible = lines.filter((l) => !needle || `${l.employee_no} ${l.employee_name}`.toLowerCase().includes(needle));

  /** What was entered for the employee goes too. */
  async function askRemove(l: PayLine) {
    const entered = Number(l.gross) !== 0 || Number(l.hours) !== 0 || (rows[l.id] ?? []).some((r) => r.hours || r.amount);
    if (entered && !(await confirm({
      title: t('payroll.removeAsk').replace('{name}', () => l.employee_name), body: t('payroll.removeBody'), confirmLabel: t('payroll.remove'), danger: true,
      facts: [[t('payroll.gross'), fmt(l.gross)]],
    }))) return;
    removeLine(l.id);
  }

  function blank(type: string, l: PayLine): Row {
    const ty = typeOf(type);
    const base = Number(l.hourly_rate);
    return { key: nextKey++, type, hours: '', amount: '', memo: '', source: '',
      rate: ty?.hourly && base > 0 ? String(Number((base * Number(ty.multiplier)).toFixed(4))) : '' };
  }
  const patch = (l: PayLine, key: number, x: Partial<Row>) => setRows(l.id, (rows[l.id] ?? []).map((r) => (r.key === key ? { ...r, ...x } : r)));
  function setType(l: PayLine, r: Row, type: string) {
    const b = blank(type, l);
    patch(l, r.key, typeOf(type)?.hourly ? { type, rate: b.rate } : { type, hours: '', rate: '' });
  }
  function add(l: PayLine, type: string) {
    const row = blank(type, l);
    focusKey.current = row.key;
    setRows(l.id, [...(rows[l.id] ?? []), row]);
  }
  function addToAll() {
    for (const l of lines) if (!rows[l.id]?.some((r) => r.type === bulk && !r.source)) setRows(l.id, [...(rows[l.id] ?? []), blank(bulk, l)]);
  }
  /** "7.5*5+4" becomes 41.5 when the field is left. */
  function settle(l: PayLine, r: Row, f: Field) {
    const v = evalAmount(r[f]);
    if (v === null || v < 0) return;
    const text = f === 'amount' ? centsText(toCents(r[f])) : String(Number(v.toFixed(DECIMALS[f])));
    if (text !== r[f]) patch(l, r.key, { [f]: text });
  }

  /** Several cells from Excel: "employee ⇥ value" rows are matched by number or name; a single column fills down. */
  function paste(e: ClipboardEvent, l: PayLine, r: Row, f: Field) {
    const text = e.clipboardData.getData('text').replace(/\r/g, '').replace(/\n+$/, '');
    if (!/[\n\t]/.test(text)) return;
    e.preventDefault();
    const data = text.split('\n').map((x) => x.split('\t').map((y) => y.trim()));
    const sets = new Map<string, string>();
    let missed = 0;
    const clean = (s: string) => s.replace(/[$,\s]/g, '');
    if (data.some((d) => d.length > 1)) {
      for (const d of data) {
        const who = lines.find((x) => d.slice(0, -1).some((c) => isEmployee(c, x)));
        const v = clean(d[d.length - 1]);
        if (who && v && !isBad(v)) sets.set(who.id, v); else if (d.some(Boolean)) missed++;
      }
    } else {
      const from = visible.indexOf(l);
      data.forEach((d, i) => {
        const who = visible[from + i];
        if (who && !isBad(clean(d[0]))) sets.set(who.id, clean(d[0])); else if (d[0]) missed++;
      });
    }
    for (const [id, v] of sets) {
      const line = lines.find((x) => x.id === id)!;
      const cur = rows[id] ?? [];
      const hit = id === l.id ? r : cur.find((x) => x.type === r.type && !x.source);
      setRows(id, hit ? cur.map((x) => (x.key === hit.key ? { ...x, [f]: v } : x)) : [...cur, { ...blank(r.type, line), [f]: v }]);
    }
    setNote(t('payroll.pasted').replace('{n}', String(sets.size)) + (missed ? ` ${t('payroll.pasteMissed').replace('{n}', String(missed))}` : ''));
  }
  /** Enter goes down the column, like a spreadsheet. */
  function onKey(e: KeyboardEvent<HTMLInputElement>, f: Field) {
    if (e.key !== 'Enter' && e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const all = [...(table.current?.querySelectorAll<HTMLInputElement>(`input[data-col="${f}"]`) ?? [])];
    const to = all[all.indexOf(e.currentTarget) + (e.key === 'ArrowUp' || e.shiftKey ? -1 : 1)];
    to?.focus();
    to?.select();
  }
  const cell = (l: PayLine, r: Row, f: Field) => (
    <input data-col={f} className={`num${isBad(r[f]) ? ' bad' : ''}`} value={r[f]} inputMode="decimal" disabled={busy}
      aria-label={`${l.employee_name} ${t(`payroll.${f}` as TKey)}`}
      onChange={(e) => patch(l, r.key, { [f]: e.target.value })} onBlur={() => settle(l, r, f)}
      onFocus={(e) => e.target.select()} onPaste={(e) => paste(e, l, r, f)} onKeyDown={(e) => onKey(e, f)} />
  );

  const lineCents = (id: string) => (rows[id] ?? []).reduce((a, r) => a + rowCents(r), 0);
  const allCents = lines.reduce((a, l) => a + lineCents(l.id), 0);
  const allHours = lines.reduce((a, l) => a + (rows[l.id] ?? []).reduce((b, r) => b + (evalAmount(r.hours) ?? 0), 0), 0);
  const label = (code: string) => t(`payroll.et.${code}` as TKey);
  const hint = (code: string) => {
    const ty = typeOf(code);
    return ty?.already_paid ? t('payroll.tax.already') : ty?.post === 'tips' ? t('payroll.tax.tips') : ty ? t(`payroll.tax.${ty.tax}` as TKey) : '';
  };

  return (
    <>
      {draft && (
        <div className="pr-tools">
          {lines.length > 8 && <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('payroll.findEmployee')} />}
          <span>
            <select value={bulk} onChange={(e) => setBulk(e.target.value)} aria-label={t('payroll.earningType')}>
              {types.map((x) => <option key={x.code} value={x.code}>{label(x.code)}</option>)}
            </select>
            <button className="ghost act" type="button" disabled={busy || !lines.length} onClick={addToAll}><Plus size={14} /> {t('payroll.addToAll')}</button>
          </span>
          {addable.length > 0 && (
            <span>
              <select value={addID} onChange={(e) => setAddID(e.target.value)} aria-label={t('payroll.addEmployee')}>
                <option value="">{t('payroll.allNotIn')} ({addable.length})</option>
                {addable.map((e) => <option key={e.id} value={e.id}>{e.employee_no} · {e.first_name} {e.last_name}</option>)}
              </select>
              <button className="ghost act" type="button" disabled={busy}
                onClick={() => { addEmployees(addID ? [addID] : addable.map((e) => e.id)); setAddID(''); }}>
                <Plus size={14} /> {t('payroll.addEmployee')}
              </button>
            </span>
          )}
        </div>
      )}
      {note && <p className="muted small" role="status">{note}</p>}
      <div className="pr-scroll">
        <table className="report pr-entry" ref={table}>
          <thead>
            <tr>
              <th>{t('payroll.employee')}</th><th>{t('payroll.earningType')}</th>
              <th className="num">{t('payroll.hours')}</th><th className="num">{t('payroll.rate')}</th><th className="num">{t('payroll.amount')}</th>
              <th>{t('payroll.memo')}</th><th className="num">{t('payroll.total')}</th>{draft && <th />}
            </tr>
          </thead>
          <tbody>
            {lines.length === 0 && <tr><td colSpan={8} className="muted">{offCycle ? t('payroll.offCycleEmpty') : t('payroll.noLines')}</td></tr>}
            {visible.map((l) => {
              const rs = rows[l.id] ?? [];
              const list: (Row | null)[] = rs.length ? rs : [null];
              return list.map((r, i) => (
                <tr key={r?.key ?? `${l.id}-none`} data-row={r?.key} className={i === 0 ? 'pr-first' : 'pr-more'}>
                  <td>{i === 0 && <><b>{l.employee_name}</b> <span className="muted small">{l.employee_no} · {l.province}</span>
                    {l.vacation_method === 'accrue' && (
                      <div className="muted small" title={t('payroll.vacBalanceHint')}>{t('payroll.vacBalance')} {fmt(l.vacation_balance)}
                        {draft && toUnits(l.vacation_balance) > 0n && <> <button className="link" type="button" disabled={busy} onClick={() => payVacation(l.id)}>{t('payroll.vacPayOut')}</button></>}</div>
                    )}</>}</td>
                  {r === null ? <td colSpan={5} className="muted">{t('payroll.noEarnings')}</td> : r.source ? (
                    <>
                      <td>{label(r.type)} <Badge tone="neutral" title={t(`payroll.source.${r.source}Hint` as TKey)}>{t(`payroll.source.${r.source}` as TKey)}</Badge></td>
                      <td className="num">{r.hours}</td><td className="num">{r.rate && Number(r.rate)}</td>
                      <td className="num">{fmtCents(rowCents(r))}</td><td />
                    </>
                  ) : draft ? (
                    <>
                      <td>
                        <select value={r.type} disabled={busy} title={hint(r.type)} aria-label={`${l.employee_name} ${t('payroll.earningType')}`}
                          onChange={(e) => setType(l, r, e.target.value)}>
                          {types.map((x) => <option key={x.code} value={x.code}>{label(x.code)}</option>)}
                        </select>
                        {(typeOf(r.type)?.tax !== 'periodic' || typeOf(r.type)?.post === 'tips') && <span className="muted pr-hint">{hint(r.type)}</span>}
                      </td>
                      <td className="num">{typeOf(r.type)?.hourly && cell(l, r, 'hours')}</td>
                      <td className="num">{typeOf(r.type)?.hourly && cell(l, r, 'rate')}</td>
                      <td className="num">{(evalAmount(r.rate) ?? 0) > 0 ? fmtCents(rowCents(r)) : cell(l, r, 'amount')}</td>
                      <td><input className="pr-memo" value={r.memo} maxLength={200} disabled={busy} aria-label={`${l.employee_name} ${t('payroll.memo')}`}
                        onChange={(e) => patch(l, r.key, { memo: e.target.value })} /></td>
                    </>
                  ) : (
                    <>
                      <td>{label(r.type)}</td><td className="num">{r.hours}</td><td className="num">{r.rate}</td>
                      <td className="num">{fmtCents(rowCents(r))}</td><td>{r.memo}</td>
                    </>
                  )}
                  <td className="num">{i === 0 && <b>{fmtCents(lineCents(l.id))}</b>}</td>
                  {draft && (
                    <td className="pr-row-actions">
                      {r && !r.source && <button className="ghost" type="button" disabled={busy} title={t('payroll.removeEarning')} aria-label={`${l.employee_name} ${t('payroll.removeEarning')}`}
                        onClick={() => setRows(l.id, rs.filter((x) => x.key !== r.key))}><X size={14} /></button>}
                      {i === list.length - 1 && <button className="ghost primary" type="button" disabled={busy} title={t('payroll.addEarning')} aria-label={`${l.employee_name} ${t('payroll.addEarning')}`}
                        onClick={() => add(l, offCycle ? 'bonus' : 'tips')}><Plus size={14} /></button>}
                      {i === 0 && <button className="ghost danger" type="button" disabled={busy} onClick={() => askRemove(l)}>{t('payroll.remove')}</button>}
                    </td>
                  )}
                </tr>
              ));
            })}
            <tr className="report-total">
              <td colSpan={2}>{t('payroll.total')} ({lines.length})</td>
              <td className="num">{allHours ? Number(allHours.toFixed(2)) : ''}</td><td /><td /><td />
              <td className="num">{fmtCents(allCents)}</td>{draft && <td />}
            </tr>
          </tbody>
        </table>
      </div>
      {draft && <p className="muted small">{t('payroll.entryTips')}</p>}
    </>
  );
}

// ── 2. Review ───────────────────────────────────────────────────────────────

/** Everything that leaves the bank for a run: net pay, CRA, and what was withheld for others. */
const cashOut = (r: PayRun) => toUnits(r.totals.net) + toUnits(r.totals.remittance) + toUnits(r.totals.withheld);
const employerCost = (l: PayLine) => toUnits(l.employer_cpp) + toUnits(l.employer_cpp2) + toUnits(l.employer_ei);

function Review({ run }: { run: PayRun }) {
  const { t } = useLang();
  const lines = run.lines ?? [];
  const has = (f: (l: PayLine) => string) => lines.some((l) => toUnits(f(l)) > 0n);
  const showCPP2 = has((l) => l.cpp2), showPaid = has((l) => l.tips_paid), showExtra = has((l) => l.non_taxable);
  const showOther = has((l) => l.other_deductions);
  const showPrev = lines.some((l) => l.previous);
  const sum = (f: (l: PayLine) => string) => fmtUnits(lines.reduce((a, l) => a + toUnits(f(l)), 0n));
  /** Net changed by more than 20% from the previous pay. */
  const jumped = (l: PayLine) => {
    if (!l.previous) return false;
    const was = toUnits(l.previous.net), now = toUnits(l.net);
    const diff = now > was ? now - was : was - now;
    return diff * 5n > was;
  };
  const zero = lines.filter((l) => toUnits(l.gross) + toUnits(l.non_taxable) === 0n);
  const changed = lines.filter(jumped);
  const names = (ls: PayLine[]) => ls.slice(0, 5).map((l) => l.employee_name).join(', ') + (ls.length > 5 ? '…' : '');
  const cut = lines.filter((l) => l.deductions?.some((d) => toUnits(d.wanted) > toUnits(d.amount)));
  const overdrawn = lines.filter((l) => toUnits(l.vacation_balance) < 0n);
  const leaving = lines.filter((l) => l.termination_date && l.termination_date <= run.pay_date && toUnits(l.vacation_balance) > 0n);
  return (
    <>
      {zero.length > 0 && <p className="je-warn">{t('payroll.warnZero').replace('{n}', String(zero.length))} {names(zero)}</p>}
      {leaving.length > 0 && <p className="je-warn">{t('payroll.warnLeaving')} {names(leaving)}</p>}
      {overdrawn.length > 0 && <p className="je-warn">{t('payroll.warnOverdrawn')} {names(overdrawn)}</p>}
      {cut.length > 0 && <p className="je-warn">{t('payroll.warnCut')} {names(cut)}</p>}
      {changed.length > 0 && <p className="je-warn">{t('payroll.warnChange').replace('{n}', String(changed.length))}</p>}
      <div className="pr-scroll">
        <table className="report">
          <thead>
            <tr>
              <th>{t('payroll.employee')}</th><th className="num">{t('payroll.hours')}</th><th className="num">{t('payroll.gross')}</th>
              <th className="num">{t('payroll.cpp')}</th>{showCPP2 && <th className="num">{t('payroll.cpp2')}</th>}<th className="num">{t('payroll.ei')}</th>
              <th className="num">{t('payroll.fedTax')}</th><th className="num">{t('payroll.provTax')}</th>
              {showOther && <th className="num">{t('payroll.otherDeductions')}</th>}
              {showPaid && <th className="num">{t('payroll.et.tips_paid')}</th>}{showExtra && <th className="num">{t('payroll.et.reimbursement')}</th>}
              <th className="num">{t('payroll.net')}</th>{showPrev && <th className="num">{t('payroll.previousNet')}</th>}
              <th className="num">{t('payroll.employerCost')}</th>
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.id} title={l.edition}>
                <td>
                  <b>{l.employee_name}</b> <span className="muted small">{l.employee_no} · {l.province}</span>
                  <div className="muted small">
                    {(l.earnings ?? []).filter((e) => toUnits(e.amount) > 0n).map((e) => `${t(`payroll.et.${e.type}` as TKey)} ${fmt(e.amount)}`).join(' · ')}
                  </div>
                  {!!l.deductions?.length && <div className="muted small">{l.deductions.filter((d) => toUnits(d.amount) > 0n).map((d) => `${t(`payroll.dt.${d.type}` as TKey)} −${fmt(d.amount)}`).join(' · ')}</div>}
                  {l.vacation_method === 'accrue' && <div className="muted small">{t('payroll.vacEarned')} +{fmt(l.vacation_accrued)} · {t('payroll.vacBalance')} {fmt(l.vacation_balance)}</div>}
                </td>
                <td className="num">{Number(l.hours) || ''}</td>
                <td className="num">{fmt(l.gross)}</td>
                <td className="num">{fmt(l.cpp)}</td>{showCPP2 && <td className="num">{fmt(l.cpp2)}</td>}<td className="num">{fmt(l.ei)}</td>
                <td className="num">{fmt(l.federal_tax)}</td><td className="num">{fmt(l.provincial_tax)}</td>
                {showOther && <td className="num">{toUnits(l.other_deductions) > 0n && fmt(l.other_deductions)}</td>}
                {showPaid && <td className="num">{toUnits(l.tips_paid) > 0n && `−${fmt(l.tips_paid)}`}</td>}
                {showExtra && <td className="num">{toUnits(l.non_taxable) > 0n && fmt(l.non_taxable)}</td>}
                <td className={`num${jumped(l) ? ' neg' : ''}`}><b>{fmt(l.net)}</b></td>
                {showPrev && <td className="num muted" title={l.previous?.pay_date}>{l.previous ? fmt(l.previous.net) : '—'}</td>}
                <td className="num">{fmtUnits(employerCost(l))}</td>
              </tr>
            ))}
            <tr className="report-total">
              <td>{t('payroll.total')} ({lines.length})</td><td className="num">{Number(run.totals.hours) || ''}</td>
              <td className="num">{fmt(run.totals.gross)}</td><td className="num">{sum((l) => l.cpp)}</td>
              {showCPP2 && <td className="num">{sum((l) => l.cpp2)}</td>}<td className="num">{sum((l) => l.ei)}</td>
              <td className="num">{sum((l) => l.federal_tax)}</td><td className="num">{sum((l) => l.provincial_tax)}</td>
              {showOther && <td className="num">{fmt(run.totals.other_deductions)}</td>}
              {showPaid && <td className="num">−{fmt(run.totals.tips_paid)}</td>}{showExtra && <td className="num">{fmt(run.totals.non_taxable)}</td>}
              <td className="num">{fmt(run.totals.net)}</td>{showPrev && <td className="num">{sum((l) => l.previous?.net ?? '0')}</td>}
              <td className="num">{fmt(run.totals.employer_cost)}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p className="muted small">
        {t('payroll.remittance')}: <b>{fmt(run.totals.remittance)}</b>
        {toUnits(run.totals.vacation_accrued) > 0n && <> · {t('payroll.vacEarned')}: <b>{fmt(run.totals.vacation_accrued)}</b></>}
        {lines[0]?.edition && <> · {t('payroll.edition')}: {lines[0].edition}</>}
      </p>
    </>
  );
}

// ── 3. Payment ──────────────────────────────────────────────────────────────

function Payments({ run, pays, setPays, books, account, setAccount }: {
  run: PayRun;
  books: ChequeBook[];
  /** The bank account the cheques are written on (GL code), "" for none. */
  account: string;
  setAccount: (code: string) => void;
  pays: Record<string, { method: PaymentMethod; ref: string }>;
  setPays: (x: Record<string, { method: PaymentMethod; ref: string }>) => void;
}) {
  const { t } = useLang();
  const [typed, setStart] = useState<string | null>(null);
  const start = typed ?? (nextCheque(books, account) || (run.next_cheque_no ?? ''));
  const lines = (run.lines ?? []).filter((l) => toUnits(l.net) > 0n);
  const cheques = lines.filter((l) => pays[l.id]?.method === 'cheque');
  const numbers = chequeNumbers(start, cheques.length);
  const tot = run.totals;
  const facts: [TKey, string][] = [
    ['payroll.gross', fmt(tot.gross)], ['payroll.deductions', fmt(tot.employee_deductions)],
    ...(toUnits(tot.other_deductions) > 0n ? [['payroll.otherDeductions', fmt(tot.other_deductions)] as [TKey, string]] : []),
    ['payroll.net', fmt(tot.net)],
    ['payroll.employerCost', fmt(tot.employer_cost)], ['payroll.remittance', fmt(tot.remittance)],
    ['payroll.cashOut', fmtUnits(cashOut(run))],
  ];
  return (
    <div className="pr-pay">
      <div>
        {cheques.length > 0 && (
          <div className="pr-tools">
            <span className="nowrap">
              {t('payroll.chequeAccount')} <select value={account} aria-label={t('payroll.chequeAccount')} onChange={(e) => { setAccount(e.target.value); setStart(null); }}>
                <option value="">{t('payroll.chequeNoAccount')}</option>
                {account && !books.some((b) => b.account === account) && <option value={account}>{account}</option>}
                {books.map((b) => <option key={b.account} value={b.account}>{b.account} · {b.name}</option>)}
              </select>
            </span>
            <span>
              {t('payroll.firstCheque')} <input className="w-120 num" value={start} inputMode="numeric" aria-label={t('payroll.firstCheque')} onChange={(e) => setStart(e.target.value)} />
              <button className="ghost act" type="button" disabled={!numbers.length}
                onClick={() => setPays({ ...pays, ...Object.fromEntries(cheques.map((l, i) => [l.id, { method: 'cheque' as const, ref: numbers[i] }])) })}>
                {t('payroll.numberCheques')} ({cheques.length})
              </button>
            </span>
          </div>
        )}
        <table className="report">
          <thead><tr><th>{t('payroll.employee')}</th><th>{t('payroll.payMethod')}</th><th>{t('payroll.payRef')}</th><th className="num">{t('payroll.net')}</th></tr></thead>
          <tbody>
            {lines.map((l) => {
              const x = pays[l.id] ?? { method: l.payment_method, ref: l.payment_ref };
              return (
                <tr key={l.id}>
                  <td><b>{l.employee_name}</b> <span className="muted small">{l.employee_no}</span></td>
                  <td>
                    <select value={x.method} aria-label={`${l.employee_name} ${t('payroll.payMethod')}`}
                      onChange={(e) => setPays({ ...pays, [l.id]: { method: e.target.value as PaymentMethod, ref: '' } })}>
                      {(['cheque', 'transfer', 'cash'] as const).map((m) => <option key={m} value={m}>{t(`payroll.pay.${m}` as TKey)}</option>)}
                    </select>
                  </td>
                  <td><input className="w-120" value={x.ref} maxLength={40} aria-label={`${l.employee_name} ${t('payroll.payRef')}`}
                    onChange={(e) => setPays({ ...pays, [l.id]: { ...x, ref: e.target.value } })} /></td>
                  <td className="num"><b>{fmt(l.net)}</b></td>
                </tr>
              );
            })}
            <tr className="report-total"><td colSpan={3}>{t('payroll.total')} ({lines.length})</td><td className="num">{fmt(tot.net)}</td></tr>
          </tbody>
        </table>
        <p className="muted small">{t('payroll.payNote')} {t('payroll.chequeNote')}</p>
      </div>
      <dl className="pr-facts">
        {facts.map(([k, v]) => <div key={k}><dt>{t(k)}</dt><dd>{v}</dd></div>)}
      </dl>
    </div>
  );
}

// ── 4. Done ─────────────────────────────────────────────────────────────────

function Done({ run, runs, companyID, onStubs }: { run: PayRun; runs: PayRun[]; companyID: string; onStubs: () => void }) {
  const { t } = useLang();
  const before = runs
    .filter((r) => r.id !== run.id && r.status === 'finalized' && r.run_type === run.run_type && r.pay_frequency === run.pay_frequency
      && (r.pay_date < run.pay_date || (r.pay_date === run.pay_date && r.finalized_at < run.finalized_at)))
    .sort((a, b) => (a.pay_date + a.finalized_at < b.pay_date + b.finalized_at ? 1 : -1))[0];
  return (
    <>
      <div className="pr-cards">
        <div><span>{t('payroll.net')}</span><b>{fmt(run.totals.net)}</b></div>
        <div><span>{t('payroll.remittance')}</span><b>{fmt(run.totals.remittance)}</b></div>
        <div><span>{t('payroll.cashOut')}</span><b>{fmtUnits(cashOut(run))}</b>
          {before && <small className="muted">{t('payroll.lastRun')} {before.pay_date}: {fmtUnits(cashOut(before))}</small>}</div>
      </div>
      <div className="pr-tools">
        <button className="primary act" type="button" onClick={onStubs}><Printer size={14} /> {t('payroll.stubs')}</button>
        {run.gl_entry_id && <Link className="ghost primary" to={`/c/${companyID}/entries/${run.gl_entry_id}`}>{t('payroll.viewEntry')}</Link>}
      </div>
      <table className="report">
        <thead><tr><th>{t('payroll.employee')}</th><th>{t('payroll.payMethod')}</th><th>{t('payroll.payRef')}</th><th className="num">{t('payroll.gross')}</th><th className="num">{t('payroll.net')}</th></tr></thead>
        <tbody>
          {(run.lines ?? []).map((l) => (
            <tr key={l.id}>
              <td><b>{l.employee_name}</b> <span className="muted small">{l.employee_no}</span></td>
              <td>{toUnits(l.net) > 0n ? t(`payroll.pay.${l.payment_method}` as TKey) : '—'}</td><td>{l.payment_ref}</td>
              <td className="num">{fmt(l.gross)}</td><td className="num"><b>{fmt(l.net)}</b></td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="muted small">{t('payroll.doneNote')}</p>
    </>
  );
}
