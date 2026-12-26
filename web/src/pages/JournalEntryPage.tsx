import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowDown, ArrowLeft, ArrowUp, Copy, ListPlus } from 'lucide-react';
import {
  correctEntry,
  currencyRate,
  getJournalEntry,
  listParties,
  listPeriods,
  listTaxCodes,
  nextEntryNo,
  postEntry,
  type JournalEntryDetail,
  type TaxCode,
} from '../lib/api';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { centsText, evalAmount, roundCents, toCents } from '../lib/calc';
import { useCompanyCurrencies } from '../lib/currencies';
import { todayStr } from '../lib/fiscalYear';
import { allReady, useNeeded } from '../lib/needed';
import { useLang } from '../lib/i18n';
import { entryNo, isEditableContent } from '../lib/journal';
import { useLeaveGuard } from '../lib/leaveGuard';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import type { Party, PeriodInfo } from '../lib/types';
import { useIdemKey } from '../lib/idempotency';
import LineGrid, { fmtAmount } from '../components/LineGrid';
import LoadProblem from '../components/LoadProblem';
import { Combobox, type ComboOption, DatePicker } from '../ui';
import { hasBadDate } from '../lib/validity';
import ActionError from '../components/ActionError';

/** Entry types a user may post by hand (the server refuses the others). */
type ManualType = 'normal' | 'adjusting' | 'opening';

interface DraftLine {
  id: number;
  account: string;
  debit: string;
  credit: string;
  memo: string;
  contact: string;
  tax: string;
}

/** Editable fields in visual column order (paste, fill-down and keys use it). */
const FIELDS = ['account', 'debit', 'credit', 'memo', 'contact', 'tax'] as const;
const BLANK_LINES = 6;

let nextLineId = 1;
const mkLine = (): DraftLine => ({ id: nextLineId++, account: '', debit: '', credit: '', memo: '', contact: '', tax: '' });
const mkLines = (n: number) => Array.from({ length: n }, mkLine);
const isBlank = (l: DraftLine) => FIELDS.every((f) => !l[f].trim());
const cents = (n: number) => fmtAmount(n / 100);

/** The content that makes an entry "unsaved". */
const contentOf = (memo: string, lines: DraftLine[]) =>
  JSON.stringify([memo, lines.filter((l) => !isBlank(l)).map((l) => FIELDS.map((f) => l[f]))]);

/**
 * The journal entry screen: a new entry, a copy of an old one (?copy=id) or
 * the correction of a posted one (?correct=id). "Post and new" starts a
 * fresh form with the same date.
 */
export default function JournalEntryPage() {
  const [params, setParams] = useSearchParams();
  const [round, setRound] = useState(0);
  const [last, setLast] = useState<{ id: string; no: string; date: string } | null>(null);
  const correct = params.get('correct') ?? '';
  const copy = correct ? '' : params.get('copy') ?? '';
  return (
    <EntryForm
      key={`${copy}|${correct}|${round}`}
      copyID={copy}
      correctID={correct}
      last={last}
      onPostedNew={(x) => {
        setLast(x);
        setRound((n) => n + 1);
        setParams({}, { replace: true });
      }}
    />
  );
}

/**
 * EntryForm — a header row (date, type, currency and rate, memo) above a
 * dense Excel-style grid. Every line is in the header's currency, as in
 * QuickBooks. Picking an account on an empty line proposes the amount that
 * balances the entry; "=" in an empty amount does the same; amounts may be
 * typed as arithmetic. Blank lines are ignored.
 */
function EntryForm({ copyID, correctID, last, onPostedNew }: {
  copyID: string;
  correctID: string;
  last: { id: string; no: string; date: string } | null;
  onPostedNew: (x: { id: string; no: string; date: string }) => void;
}) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const listPath = `/c/${companyID}/entries`;
  const cur = useCompanyCurrencies(companyID);
  const chart = useChartAccounts(companyID);
  const sourceID = correctID || copyID;

  const [date, setDate] = useState(() => last?.date ?? todayStr());
  const [memo, setMemo] = useState('');
  const [entryType, setEntryType] = useState<ManualType>('normal');
  const [currency, setCurrency] = useState('');
  const [rate, setRate] = useState('1');
  const [rateNote, setRateNote] = useState('');
  const [lines, setLines] = useState<DraftLine[]>(() => mkLines(BLANK_LINES));
  const [clean, setClean] = useState(() => contentOf('', []));
  const [source, setSource] = useState<JournalEntryDetail | null>(null);
  const [revDate, setRevDate] = useState('');
  const [reason, setReason] = useState('');
  const [loading, setLoading] = useState(!!sourceID);
  const [blocked, setBlocked] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [next, setNext] = useState('');
  const calendar = useNeeded(async () => (await listPeriods(companyID)) ?? [], [] as PeriodInfo[], [companyID]);
  const people = useNeeded(async () => (await listParties(companyID, 'all')) ?? [], [] as Party[], [companyID]);
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);
  const periods = calendar.ready ? calendar.data : null;
  const needs = [chart, cur, calendar, people, taxes];
  const ready = allReady(needs);
  const gridBox = useRef<HTMLDivElement>(null);
  // One key per form: a retry after a lost response posts nothing twice.
  const idemKey = useIdemKey('entry');
  // The corrected entry's own rate stays as posted until its date changes.
  const keepRate = useRef('');

  const base = cur.base;
  const entryCur = currency || base;
  const foreign = entryCur !== base;
  const dirty = contentOf(memo, lines) !== clean;
  const release = useLeaveGuard(dirty || reason.trim() !== '');

  // Load the entry to copy or correct.
  useEffect(() => {
    if (!sourceID) return;
    let live = true;
    Promise.all([getJournalEntry(companyID, sourceID), listPeriods(companyID)])
      .then(([d, ps]) => {
        if (!live) return;
        setSource(d);
        if (!isEditableContent(d) || (correctID && !d.reversible)) {
          setBlocked(true);
          setError(t(correctID ? 'je.cannotCorrect' : 'je.cannotCopy'));
          return;
        }
        const filled = d.lines.map((l): DraftLine => ({
          ...mkLine(),
          account: l.account_code,
          debit: toCents(l.debit) ? centsText(toCents(l.debit)) : '',
          credit: toCents(l.credit) ? centsText(toCents(l.credit)) : '',
          memo: l.memo ?? '',
          contact: l.contact_id ?? '',
          tax: l.tax_code ?? '',
        }));
        setLines([...filled, ...mkLines(Math.max(1, BLANK_LINES - filled.length))]);
        setMemo(d.memo);
        setEntryType(d.entry_type as ManualType);
        setCurrency(d.lines[0].currency);
        if (correctID) {
          // Reversal and replacement take the entry's own date while its
          // period is open; after a close they go on today's date.
          const open = ps.some((p) => p.status === 'open' && p.start_date <= d.entry_date && d.entry_date <= p.end_date);
          const on = open || todayStr() < d.entry_date ? d.entry_date : todayStr();
          setDate(on);
          setRevDate(on);
          setRate(String(parseFloat(d.lines[0].rate)));
          keepRate.current = `${d.lines[0].currency}|${on}`;
          setClean(contentOf(d.memo, filled));
        }
      })
      .catch((e) => {
        if (!live) return;
        setBlocked(true);
        setError(e instanceof Error ? e.message : t('common.loadFailed'));
      })
      .finally(() => live && setLoading(false));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, sourceID]);

  // Prefill the rate of a foreign entry from the rate table (the previous
  // day's close, as documents use); the user may override it.
  useEffect(() => {
    setRateNote('');
    if (!cur.ready || !foreign) {
      if (!foreign) setRate('1');
      return;
    }
    if (keepRate.current === `${entryCur}|${date}`) return;
    let live = true;
    currencyRate(companyID, entryCur, date)
      .then((r) => live && setRate(r.rate))
      .catch(() => {
        if (!live) return;
        setRate('');
        setRateNote(t('ledger.rateMissing'));
      });
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, entryCur, date, foreign, cur.ready]);

  // Preview of the number this entry will get.
  useEffect(() => {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return;
    let live = true;
    nextEntryNo(companyID, date)
      .then((n) => live && setNext(n.entry_no ? entryNo({ ...n, entry_no: n.entry_no + (correctID ? 1 : 0) }) : ''))
      .catch(() => live && setNext(''));
    return () => {
      live = false;
    };
  }, [companyID, date, correctID]);

  // ── Pickers ──
  const accountOpts = useMemo(() => postableOptions(chart.accounts, { currency: entryCur, base }), [chart.accounts, entryCur, base]);
  const partyOpts = useMemo(() => partyOptions(people.data, t('party.bothMark')), [people.data, t]);
  const taxOpts = useMemo(() => taxOptions(taxes.data), [taxes.data]);

  // ── Totals, in whole cents ──
  const rateNum = foreign ? evalAmount(rate) ?? 0 : 1;
  const totals = useMemo(() => {
    let d = 0, c = 0, bd = 0, bc = 0;
    for (const l of lines) {
      const ld = toCents(l.debit), lc = toCents(l.credit);
      d += ld;
      c += lc;
      // Per line, rounded to cents: the rule the server applies.
      bd += roundCents(ld * rateNum);
      bc += roundCents(lc * rateNum);
    }
    return { d, c, bd, bc };
  }, [lines, rateNum]);
  const used = lines.filter((l) => !isBlank(l));
  const balanced = totals.d === totals.c && totals.bd === totals.bc && totals.d > 0;

  // ── Period of the entry date ──
  const periodOf = (d: string) => periods?.find((p) => p.start_date <= d && d <= p.end_date);
  const period = periodOf(date);
  const periodNote: { text: string; adjust?: boolean } | null =
    !periods || !date ? null
      : !period ? { text: t('je.period.none') }
        : period.status === 'closed' ? { text: t('je.period.closed') }
          : period.status === 'locked' && entryType !== 'adjusting' ? { text: t('je.period.locked'), adjust: true }
            : null;
  const revNote = correctID && periods && revDate && periodOf(revDate)?.status !== 'open' ? t('je.period.reverse') : '';

  // A message about the entry goes stale as soon as the entry changes.
  useEffect(() => {
    if (!blocked) setError('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lines, date, entryCur, rate, entryType, revDate]);

  // ── Editing lines ──
  const update = (id: number, patch: Partial<DraftLine>) =>
    setLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));

  /** The amount that balances the entry when put on line `id`, by side. */
  function balancing(ls: DraftLine[], id: number): Partial<DraftLine> | null {
    const diff = ls.reduce((s, l) => (l.id === id ? s : s + toCents(l.debit) - toCents(l.credit)), 0);
    if (!diff) return null;
    return diff > 0 ? { debit: '', credit: centsText(diff) } : { debit: centsText(-diff), credit: '' };
  }

  /** Picking an account on a line without an amount proposes the balance. */
  function setAccount(id: number, account: string) {
    setLines((ls) => ls.map((l) => {
      if (l.id !== id) return l;
      const auto = account && !l.debit && !l.credit ? balancing(ls, id) : null;
      return { ...l, account, ...auto };
    }));
  }

  /** On leaving an amount: work out arithmetic; a negative goes to the other side. */
  function commitAmount(id: number, side: 'debit' | 'credit') {
    setLines((ls) => ls.map((l) => {
      if (l.id !== id || !l[side].trim()) return l;
      const v = evalAmount(l[side]);
      if (v === null) return l;
      const c = roundCents(v * 100);
      const other = side === 'debit' ? 'credit' : 'debit';
      if (c < 0) return { ...l, [side]: '', [other]: centsText(-c) };
      return { ...l, [side]: c ? centsText(c) : '' };
    }));
  }

  const at = (idx: number, fn: (ls: DraftLine[]) => DraftLine[]) => {
    if (idx >= 0) setLines(fn);
  };
  const insertAbove = (idx: number) => at(idx, (ls) => [...ls.slice(0, idx), mkLine(), ...ls.slice(idx)]);
  const duplicate = (idx: number) => at(idx, (ls) => [...ls.slice(0, idx + 1), { ...ls[idx], id: nextLineId++ }, ...ls.slice(idx + 1)]);
  const moveLine = (idx: number, by: 1 | -1) => setLines((ls) => {
    const to = idx + by;
    if (to < 0 || to >= ls.length) return ls;
    const out = ls.slice();
    [out[idx], out[to]] = [out[to], out[idx]];
    return out;
  });
  const remove = (idx: number) => setLines((ls) => (ls.length > 2 ? ls.filter((_, i) => i !== idx) : ls.map((l, i) => (i === idx ? mkLine() : l))));

  function focusCell(r: number, c: number) {
    setTimeout(() => gridBox.current?.querySelector<HTMLElement>(`[data-grid-r="${r}"][data-grid-c="${c}"] input`)?.focus(), 0);
  }

  /** Grid shortcuts; returns true when the key was used. */
  function onCellKey(e: KeyboardEvent, r: number, c: number): boolean {
    const field = FIELDS[c];
    const l = lines[r];
    if (e.key === '=' && (field === 'debit' || field === 'credit') && !l.debit && !l.credit) {
      const fill = balancing(lines, l.id);
      if (!fill) return false;
      update(l.id, fill);
      const el = e.target as HTMLInputElement;
      if (fill[field]) setTimeout(() => el.select(), 0);
      return true;
    }
    if (e.ctrlKey && e.shiftKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      const by = e.key === 'ArrowUp' ? -1 : 1;
      if (r + by >= 0 && r + by < lines.length) {
        moveLine(r, by);
        focusCell(r + by, c);
      }
      return true;
    }
    if (e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'd') {
      duplicate(r);
      focusCell(r + 1, c);
      return true;
    }
    if (e.ctrlKey && e.key === 'Insert') {
      insertAbove(r);
      focusCell(r, 0);
      return true;
    }
    return false;
  }

  /** A pasted cell as a picker value: the value itself, its label, or the text before "·". */
  function resolve(opts: ComboOption[], text: string): string {
    const s = text.trim().toLowerCase();
    if (!s) return '';
    const code = s.split(/[\s·]/)[0];
    const hit = opts.find((o) => o.value.toLowerCase() === s || o.label.toLowerCase() === s)
      ?? opts.find((o) => o.label.toLowerCase().split(' · ')[1] === s)
      ?? opts.find((o) => o.value.toLowerCase() === code);
    return hit?.value ?? '';
  }

  /** Paste a clipboard grid anchored at startRow; columns map in visual order. */
  function pasteGrid(startRow: number, data: string[][]) {
    setLines((ls) => {
      const out = ls.slice();
      while (out.length < startRow + data.length) out.push(mkLine());
      data.forEach((row, i) => {
        const patch: Partial<DraftLine> = {};
        FIELDS.forEach((f, c) => {
          const v = row[c];
          if (v === undefined) return;
          if (f === 'account') patch.account = resolve(accountOpts, v);
          else if (f === 'contact') patch.contact = resolve(partyOpts, v);
          else if (f === 'tax') patch.tax = resolve(taxOpts, v);
          else if (f === 'memo') patch.memo = v.trim();
          else patch[f] = toCents(v.replace(/[$]/g, '')) ? centsText(toCents(v.replace(/[$]/g, ''))) : '';
        });
        out[startRow + i] = { ...out[startRow + i], ...patch };
      });
      return out;
    });
  }

  /** Fill handle: copy a value into the same column down to endRow. */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    const f = FIELDS[col];
    if (!f) return;
    setLines((ls) => {
      const out = ls.slice();
      while (out.length <= endRow) out.push(mkLine());
      for (let i = startRow + 1; i <= endRow; i++) out[i] = { ...out[i], [f]: value };
      return out;
    });
  }

  // ── Posting ──
  /** What stops the entry from posting, or ''. */
  function problem(): string {
    if (!ready) return t('load.wait');
    if (hasBadDate()) return t('ui.date.invalid');
    if (!date) return t('je.err.date');
    if (periodNote) return periodNote.text;
    if (revNote) return revNote;
    if (foreign && !(rateNum > 0)) return t('ledger.errRate');
    for (let i = 0; i < lines.length; i++) {
      const l = lines[i];
      if (isBlank(l)) continue;
      const n = String(i + 1);
      if (!l.account) return t('je.err.account').replace('{n}', n);
      for (const v of [l.debit, l.credit]) {
        const x = v.trim() ? evalAmount(v) : 0;
        if (x === null || x < 0) return t('je.err.amount').replace('{n}', n);
      }
      const d = toCents(l.debit), c = toCents(l.credit);
      if (!d && !c) return t('je.err.noAmount').replace('{n}', n);
      if (d && c) return t('je.err.bothSides').replace('{n}', n);
    }
    if (used.length < 2) return t('je.err.lines');
    if (totals.d !== totals.c) return t('je.err.diff').replace('{x}', cents(Math.abs(totals.d - totals.c)));
    if (totals.bd !== totals.bc) return t('je.err.baseDiff').replace('{x}', `${cents(Math.abs(totals.bd - totals.bc))} ${base}`);
    return '';
  }

  async function post(andNew: boolean) {
    if (busy || blocked || loading) return;
    const p = problem();
    if (p) {
      setError(p);
      return;
    }
    setError('');
    setBusy(true);
    try {
      const body = {
        entry_date: date,
        entry_type: entryType,
        memo: memo.trim(),
        idempotency_key: idemKey.current,
        lines: used.map((l) => ({
          account_code: l.account,
          debit: centsText(toCents(l.debit)),
          credit: centsText(toCents(l.credit)),
          // Informational: the server computes base amounts from the rate.
          base_debit: centsText(roundCents(toCents(l.debit) * rateNum)),
          base_credit: centsText(roundCents(toCents(l.credit) * rateNum)),
          currency: entryCur,
          rate: foreign ? String(rateNum) : '1',
          contact_id: l.contact || undefined,
          tax_code_id: l.tax || undefined,
          memo: l.memo.trim() || undefined,
        })),
      };
      const res = correctID
        ? await correctEntry(companyID, correctID, {
            ...body,
            reverse_date: revDate,
            reason: reason.trim() || t('je.correctReason').replace('{no}', source ? entryNo(source) : ''),
          })
        : await postEntry(companyID, body);
      release();
      if (andNew) onPostedNew({ id: res.entry_id, no: entryNo(res), date });
      else navigate(`${listPath}/${res.entry_id}`, { replace: true });
    } catch (e) {
      // The key stays: a refused entry never used it, and if only the reply
      // was lost, posting again returns the entry already posted.
      setError(e instanceof Error ? e.message : t('common.postFailed'));
      setBusy(false);
    }
  }

  // Ctrl+Enter: leave the cell first, so what was typed in it counts.
  const postRef = useRef(post);
  postRef.current = post;
  function onFormKey(e: KeyboardEvent) {
    if (e.key !== 'Enter' || !(e.ctrlKey || e.metaKey)) return;
    e.preventDefault();
    e.stopPropagation();
    (document.activeElement as HTMLElement | null)?.blur();
    const andNew = e.shiftKey && !correctID;
    setTimeout(() => postRef.current(andNew), 0);
  }

  const diff = Math.abs(totals.d - totals.c);
  const picker = { inGrid: true };

  return (
    <div className="page">
      <main className="content je-page" onKeyDownCapture={onFormKey}>
        <header className="page-head">
          <Link className="ghost back-link" to={correctID ? `${listPath}/${correctID}` : listPath}>
            <ArrowLeft size={14} /> {t(correctID ? 'common.back' : 'ledger.journal')}
          </Link>
          <h1>{correctID && source ? `${t('je.correct')} ${entryNo(source)}` : t('je.new')}</h1>
          {next && <span className="muted small">{t('je.next').replace('{no}', next)}</span>}
        </header>

        {last && !dirty && (
          <div className="ok je-posted">
            {t('ledger.postedNo').replace('{no}', last.no)} · <Link to={`${listPath}/${last.id}`}>{t('je.view')}</Link>
          </div>
        )}
        {loading && <p className="muted">{t('common.loading')}</p>}

        {!loading && !blocked && (
          <section className="card entry-card" data-create="journal">
            {correctID && source && (
              <div className="je-correct">
                <p>{t('je.correctHint').replace('{no}', entryNo(source))}</p>
                <div className="entry-head">
                  <div className="fld">
                    <span>{t('journal.reverseDate')}</span>
                    <DatePicker value={revDate} onChange={setRevDate} min={source.entry_date} ariaLabel={t('journal.reverseDate')} />
                  </div>
                  <div className="fld grow">
                    <span>{t('je.reason')}</span>
                    <input value={reason} onChange={(e) => setReason(e.target.value)}
                      placeholder={t('je.correctReason').replace('{no}', entryNo(source))} />
                  </div>
                </div>
                {revNote && <p className="je-warn">{revNote}</p>}
              </div>
            )}

            <div className="entry-head">
              <div className="fld je-date">
                <span>{t('ledger.date')}</span>
                <DatePicker value={date} onChange={setDate} ariaLabel={t('ledger.date')} />
              </div>
              <div className="fld">
                <span>{t('ledger.entryType')}</span>
                <select value={entryType} onChange={(e) => setEntryType(e.target.value as ManualType)} className="w-120"
                  title={t('ledger.entryTypeHint')}>
                  <option value="normal">{t('ledger.type.normal')}</option>
                  <option value="adjusting">{t('ledger.type.adjusting')}</option>
                  <option value="opening">{t('ledger.type.opening')}</option>
                </select>
              </div>
              <div className="fld">
                <span>{t('ledger.currency')}</span>
                <select value={entryCur} onChange={(e) => setCurrency(e.target.value)} className="w-80"
                  disabled={cur.codes.length <= 1} title={cur.codes.length <= 1 ? t('chart.currencyEnableHint') : undefined}>
                  {(cur.codes.includes(entryCur) ? cur.codes : [entryCur, ...cur.codes]).map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </div>
              {foreign && (
                <div className="fld">
                  <span>{t('ledger.rate')}</span>
                  <input value={rate} onChange={(e) => setRate(e.target.value)} className="w-120 num" inputMode="decimal" />
                </div>
              )}
              <div className="fld grow">
                <span>{t('ledger.memo')}</span>
                <input value={memo} onChange={(e) => setMemo(e.target.value)} placeholder={t('ledger.memoPh')} />
              </div>
            </div>
            {foreign && (
              <div className="muted small entry-rate-note">
                {rateNote || t('ledger.rateHint').replace('{cur}', entryCur).replace('{base}', base).replace('{rate}', rate || '?')}
              </div>
            )}
            {periodNote && (
              <p className="je-warn">
                {periodNote.text}
                {periodNote.adjust && <button className="link" onClick={() => setEntryType('adjusting')}>{t('je.period.useAdjusting')}</button>}
              </p>
            )}

            <div ref={gridBox} className="je-grid">
              <LineGrid
                rows={lines}
                keyOf={(l) => String(l.id)}
                onRemove={remove}
                onEnterNewLine={() => setLines((ls) => [...ls, mkLine()])}
                onPasteGrid={pasteGrid}
                pasteInPickers
                onFillDown={fillDown}
                onCellKey={onCellKey}
                rowActions={(idx) => (
                  <span className="je-row-actions">
                    <button className="ghost" tabIndex={-1} title={t('je.row.insert')} aria-label={t('je.row.insert')} onClick={() => insertAbove(idx)}><ListPlus size={14} /></button>
                    <button className="ghost" tabIndex={-1} title={t('je.row.duplicate')} aria-label={t('je.row.duplicate')} onClick={() => duplicate(idx)}><Copy size={14} /></button>
                    <button className="ghost" tabIndex={-1} title={t('je.row.up')} aria-label={t('je.row.up')} disabled={idx === 0} onClick={() => moveLine(idx, -1)}><ArrowUp size={14} /></button>
                    <button className="ghost" tabIndex={-1} title={t('je.row.down')} aria-label={t('je.row.down')} disabled={idx === lines.length - 1} onClick={() => moveLine(idx, 1)}><ArrowDown size={14} /></button>
                  </span>
                )}
                cols={[
                  {
                    title: t('ledger.account'), width: 250, get: (l) => l.account,
                    render: (l) => (
                      <Combobox {...picker} value={l.account} onChange={(v) => (v === l.account ? undefined : setAccount(l.id, v))}
                        options={accountOpts} placeholder={isBlank(l) ? '' : t('search.typeAcct')} ariaLabel={t('ledger.account')} />
                    ),
                  },
                  {
                    title: t('ledger.debit'), className: 'num', width: 120, kind: 'amount', get: (l) => l.debit,
                    set: (l, v) => update(l.id, v ? { debit: v, credit: '' } : { debit: v }),
                    commit: (l) => commitAmount(l.id, 'debit'),
                  },
                  {
                    title: t('ledger.credit'), className: 'num', width: 120, kind: 'amount', get: (l) => l.credit,
                    set: (l, v) => update(l.id, v ? { credit: v, debit: '' } : { credit: v }),
                    commit: (l) => commitAmount(l.id, 'credit'),
                  },
                  { title: t('ledger.memo'), get: (l) => l.memo, set: (l, v) => update(l.id, { memo: v }) },
                  {
                    title: t('je.contact'), width: 170, get: (l) => l.contact,
                    render: (l) => (
                      <Combobox {...picker} value={l.contact} onChange={(v) => update(l.id, { contact: v })}
                        options={partyOpts} emptyLabel={t('je.noContact')} ariaLabel={t('je.contact')} />
                    ),
                  },
                  {
                    title: t('doc.tax'), width: 120, get: (l) => l.tax,
                    render: (l) => (
                      <Combobox {...picker} value={l.tax} onChange={(v) => update(l.id, { tax: v })}
                        options={taxOpts} emptyLabel={t('doc.noTax')} ariaLabel={t('doc.tax')} />
                    ),
                  },
                ]}
                footer={(_, i) => (i === 0 ? `${t('common.total')} (${entryCur})` : i === 1 ? cents(totals.d) : i === 2 ? cents(totals.c) : null)}
              />
            </div>

            <div className="entry-actions je-actions">
              <button className="ghost" onClick={() => setLines((ls) => [...ls, mkLine()])}>+ {t('ledger.addLine')}</button>
              <div className="totals" role="status">
                {foreign && <span className="lbl">{base} {cents(totals.bd)} / {cents(totals.bc)}</span>}
                {balanced && <span className="ok">✓ {t('ledger.balance')}</span>}
                {!balanced && diff > 0 && (
                  <span className="bad">{t(totals.d > totals.c ? 'je.needCredit' : 'je.needDebit').replace('{x}', cents(diff))}</span>
                )}
              </div>
              <Link className="ghost" to={correctID ? `${listPath}/${correctID}` : listPath}>{t('common.cancel')}</Link>
              {!correctID && (
                <button onClick={() => post(true)} disabled={busy || !ready} title="Ctrl+Shift+Enter">{t('je.postNew')}</button>
              )}
              <button className="primary" onClick={() => post(false)} disabled={busy || !ready} title="Ctrl+Enter">
                {t(busy ? 'ledger.posting' : correctID ? 'je.postCorrect' : 'ledger.post')}
              </button>
            </div>
          </section>
        )}
        {!blocked && <LoadProblem of={needs} />}
        <ActionError text={error} />
        {!loading && !blocked && <p className="muted small je-tips">{t('je.tips')}</p>}
      </main>
    </div>
  );
}
