import { Fragment, useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, ChevronDown, ChevronRight, Columns3, Download, PanelLeft, Plus, RefreshCw, Trash2, Undo2 } from 'lucide-react';
import LoadProblem from '../components/LoadProblem';
import Combobox from '../components/Combobox';
import IntakeColumns from '../components/IntakeColumns';
import IntakeOriginal, { useHideOriginal } from '../components/IntakeOriginal';
import IntakeLineEditor from '../components/IntakeLineEditor';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { friendlyError, listBankAccounts, listParties, listTaxCodes } from '../lib/api';
import { allReady, useNeeded } from '../lib/needed';
import { useLang, type TKey } from '../lib/i18n';
import {
  addIntakeLine, deleteIntakeLine, discardIntake, editIntakeLine, getIntake, intakeFileURL, isBlocked, isReading, isVisual, postIntake,
  refreshIntake, retryIntake, setIntakeHeader, setIntakeLayout, tickIntake, undoIntake,
  type IntakeLine, type IntakeReview, type LineAction, type LineEdit, type Outcome,
} from '../lib/intake';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import type { BankAccount, Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { confirm, DatePicker, MessageBar, Tabs, toast } from '../ui';

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));
const amt = (s: string) => fmtUnits(toUnits(s));

type Tab = 'all' | 'check' | 'ready' | 'known' | 'posted';
const inTab: Record<Tab, (l: IntakeLine) => boolean> = {
  all: () => true,
  check: (l) => l.status === 'pending' && !l.ticked,
  ready: (l) => l.status === 'pending' && l.ticked,
  known: (l) => ['existing', 'duplicate', 'skipped'].includes(l.status),
  posted: (l) => l.status === 'posted',
};

/** A balance of the statement, saved on leaving the field. What a card owes is shown without its sign. */
function BalanceField({ label, value, owed, disabled, onSave }: {
  label: string;
  value: string | null;
  owed: boolean;
  disabled: boolean;
  onSave: (v: string) => void;
}) {
  const show = (v: string | null) => (v === null ? '' : fmtUnits(owed ? -toUnits(v) : toUnits(v)));
  const [text, setText] = useState(show(value));
  useEffect(() => setText(show(value)), [value, owed]); // eslint-disable-line react-hooks/exhaustive-deps
  function save() {
    const v = text.trim().replace(/,/g, '');
    if (text.trim() === show(value)) return;
    onSave(owed && /^-?[\d.]+$/.test(v) ? plainUnits(-toUnits(v)) : v);
  }
  return (
    <label>{label}
      <input className="num" inputMode="decimal" value={text} disabled={disabled} onChange={(e) => setText(e.target.value)}
        onBlur={save} onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }} />
    </label>
  );
}

/** A transaction the reading missed. */
function AddLine({ date, onAdd, onClose }: { date: string; onAdd: (l: { date: string; description: string; amount: string }) => void; onClose: () => void }) {
  const { t } = useLang();
  const [on, setOn] = useState(date);
  const [description, setDescription] = useState('');
  const [amount, setAmount] = useState('');
  function submit(e: FormEvent) {
    e.preventDefault();
    onAdd({ date: on, description, amount });
    setDescription('');
    setAmount('');
  }
  return (
    <form className="ik-read ik-add" onSubmit={submit}>
      <label>{t('intake.date')}<DatePicker value={on} onChange={setOn} ariaLabel={t('intake.date')} /></label>
      <label className="grow">{t('intake.desc')}<input autoFocus value={description} maxLength={200} onChange={(e) => setDescription(e.target.value)} /></label>
      <label>{t('intake.amount')}<input className="num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} /></label>
      <button type="submit" className="primary" disabled={!on || toUnits(amount) === 0n}>{t('intake.addLine')}</button>
      <button type="button" className="ghost" onClick={onClose}>{t('intake.close')}</button>
      <small className="muted">{t('intake.addLineHint')}</small>
    </form>
  );
}

/** One uploaded statement: the original beside what was read, to correct, approve and post. */
export default function IntakeReviewPage({ onBill }: {
  /** Reads the file as a vendor bill instead. */
  onBill: () => Promise<void>;
}) {
  const { companyID = '', docID = '' } = useParams();
  const [query] = useSearchParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  const canEdit = !!company?.Role && company.Role !== 'viewer';
  const base = `/c/${companyID}`;

  const [r, setR] = useState<IntakeReview | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [posting, setPosting] = useState(false);
  const [tab, setTab] = useState<Tab>('all');
  const [current, setCurrent] = useState('');
  const [open, setOpen] = useState('');
  const [page, setPage] = useState(1);
  const [hide, setHide] = useHideOriginal();
  const [columns, setColumns] = useState(false);
  const [adding, setAdding] = useState(false);
  usePageTitle(r?.file_name, t('intake.title'));

  const chart = useChartAccounts(companyID);
  const bankList = useNeeded(async () => (await listBankAccounts(companyID)) ?? [], [] as BankAccount[], [companyID]);
  const people = useNeeded(async () => (await listParties(companyID, 'all')) ?? [], [] as Party[], [companyID]);
  const codes = useNeeded(async () => taxOptions((await listTaxCodes(companyID)) ?? []), [] as ReturnType<typeof taxOptions>, [companyID]);
  const needs = [chart, bankList, people, codes];
  const { accounts } = chart;
  const { data: banks } = bankList;
  const { data: parties } = people;
  const { data: taxes } = codes;

  // Changes go to the server one after another; each answer is the whole
  // document, so the last one is what counts.
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const shown = useRef('');
  shown.current = docID;
  const run = useCallback((fn: () => Promise<IntakeReview | void>) => {
    setBusy(true);
    const mine = chain.current.then(async () => {
      try {
        const x = await fn();
        // Only a plain read brings the first rows of a CSV file.
        if (x && shown.current === x.id) setR((was) => ({ ...x, rows: x.rows ?? (was?.id === x.id ? was.rows : undefined) }));
        return true;
      } catch (e) {
        setError(message(e));
        return false;
      }
    });
    chain.current = mine;
    mine.then(() => { if (chain.current === mine) setBusy(false); });
    return mine;
  }, []);

  useEffect(() => {
    setR(null);
    setError('');
    setOpen('');
    setCurrent('');
    setTab('all');
    setPage(1);
    setColumns(false);
    run(() => getIntake(companyID, docID));
  }, [companyID, docID, run]);

  // Once it is read, compare it with the books as they are now.
  const status = r?.id === docID ? r.status : undefined;
  const reviewing = status === 'review' || status === 'done';
  useEffect(() => {
    if (!canEdit || !reviewing) return;
    run(() => refreshIntake(companyID, docID).catch(() => undefined));
  }, [canEdit, reviewing, companyID, docID, run]);
  useEffect(() => {
    if (!status || !isReading(status)) return;
    const id = setInterval(() => run(() => getIntake(companyID, docID)), 2000);
    return () => clearInterval(id);
  }, [status, companyID, docID, run]);

  const lines = useMemo(() => r?.lines ?? [], [r]);
  // Coming from an entry: show its line.
  const wanted = query.get('entry');
  const jumped = useRef('');
  useEffect(() => {
    const l = wanted && jumped.current !== wanted + docID ? lines.find((x) => x.ledger_entry_id === wanted) : undefined;
    if (!l) return;
    jumped.current = wanted + docID;
    setCurrent(l.id);
    if (l.page > 0) setPage(l.page);
    setTimeout(() => document.getElementById(`ik-${l.id}`)?.scrollIntoView({ block: 'center' }), 0);
  }, [wanted, docID, lines]);

  const accountOptions = useMemo(() => postableOptions(accounts, { bank: false }), [accounts]);
  const names = useMemo(() => Object.fromEntries(parties.map((p) => [p.id, p.name])), [parties]);
  const sides = useMemo(() => ({
    in: partyOptions(parties.filter((p) => p.type !== 'vendor'), ''),
    out: partyOptions(parties.filter((p) => p.type !== 'customer'), ''),
  }), [parties]);

  const card = !!r?.account?.card;
  const bookable = (l: IntakeLine) => l.status === 'pending' && !!r?.account_id && !isBlocked(l);
  const list = lines.filter(inTab[tab]);
  const ticked = lines.filter((l) => l.ticked && bookable(l));
  const total = (way: 1 | -1) => ticked.reduce((s, l) => { const u = toUnits(l.amount); return (way > 0) === (u > 0n) ? s + u : s; }, 0n);
  const tickable = list.filter(bookable);
  const allTicked = tickable.length > 0 && tickable.every((l) => l.ticked);
  const posted = lines.filter((l) => l.status === 'posted').length;
  const editable = canEdit && reviewing;

  const edit = (l: IntakeLine, e: LineEdit) => run(() => editIntakeLine(companyID, l.id, e));
  function tick(ids: string[], on: boolean) {
    const mark = () => setR((x) => x && { ...x, lines: (x.lines ?? []).map((l) => (ids.includes(l.id) ? { ...l, ticked: on } : l)) });
    mark();
    // Marked again after the answer: one to an earlier change may have come in between.
    run(async () => { await tickIntake(companyID, docID, ids, on); mark(); }).then((ok) => { if (!ok) run(() => getIntake(companyID, docID)); });
  }
  async function finish(what: Promise<Outcome>, done: TKey) {
    const o = await what;
    if (o.done > 0) toast.success(t(done).replace('{n}', String(o.done)));
    const failed = o.failed ?? [];
    if (failed.length > 0) {
      const why = new Set(failed.map((f) => friendlyError({ code: f.code, message: f.text }) || f.text));
      setError(`${t('intake.failedN').replace('{n}', String(failed.length))}: ${[...why].slice(0, 3).join('; ')}`);
    }
    return o.review;
  }
  async function post() {
    if (ticked.length === 0 || posting) return;
    setError('');
    setPosting(true);
    // Wait for ticks and changes still on their way.
    const ok = await run(() => finish(postIntake(companyID, docID, ticked.map((l) => l.id)), 'intake.postedN'));
    if (!ok) await run(() => getIntake(companyID, docID)); // some may have been posted
    setPosting(false);
  }
  async function undo(l?: IntakeLine) {
    const title = l ? t('intake.undoOneAsk') : t('intake.undoAllAsk').replace('{n}', String(posted));
    if (!(await confirm({ title, body: t('intake.undoBody'), confirmLabel: t('intake.undoOne'), danger: true }))) return;
    setError('');
    if (!(await run(() => finish(undoIntake(companyID, docID, l ? [l.id] : []), 'intake.undoneN')))) run(() => getIntake(companyID, docID));
  }
  /** Reads the file again, after a change of its columns or from the start. */
  const again = (fn: () => Promise<unknown>) => {
    setColumns(false);
    setError('');
    run(async () => { await fn(); return getIntake(companyID, docID); });
  };
  async function retry() {
    if (lines.length > 0 && !(await confirm({ title: t('intake.retryAsk'), body: t('intake.retryBody'), confirmLabel: t('intake.retry') }))) return;
    again(() => retryIntake(companyID, docID));
  }
  async function discard() {
    if (!r || !(await confirm({ title: t('intake.discardAsk').replace('{f}', r.file_name), body: t('intake.discardBody'), confirmLabel: t('intake.discard'), danger: true }))) return;
    try {
      await discardIntake(companyID, docID);
      navigate(`${base}/intake`);
    } catch (e) {
      setError(message(e));
    }
  }

  function choose(l: IntakeLine) {
    setCurrent(l.id);
    if (l.page > 0) setPage(l.page);
  }
  function onRowKey(e: KeyboardEvent<HTMLTableRowElement>, l: IntakeLine) {
    if (e.target !== e.currentTarget) return; // a field inside the row
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const to = list[list.findIndex((x) => x.id === l.id) + (e.key === 'ArrowDown' ? 1 : -1)];
      if (to) document.getElementById(`ik-${to.id}`)?.focus();
    } else if (e.key === ' ') {
      if (editable && bookable(l)) tick([l.id], !l.ticked);
    } else if (e.key === 'Enter') {
      if (editable && l.status !== 'posted') setOpen((o) => (o === l.id ? '' : l.id));
    } else return;
    e.preventDefault();
  }

  function kinds(l: IntakeLine): LineAction[] {
    const k: LineAction[] = toUnits(l.amount) > 0n ? (card ? ['entry', 'transfer'] : ['entry', 'receipt', 'transfer', 'deposit']) : ['entry', 'payment', 'transfer'];
    return k.includes(l.action) ? k : [...k, l.action];
  }

  /** What the line is, or will be, in the books. */
  function booking(l: IntakeLine) {
    if (l.status === 'posted' || l.status === 'existing') {
      return (
        <>
          <span className={l.status === 'posted' ? 'badge-ok' : 'badge-muted'}>{t(`intake.is.${l.status}` as TKey)}</span>{' '}
          {l.ledger_entry_id && <Link to={`${base}/entries/${l.ledger_entry_id}`}>{l.posted_no || l.ledger_label}</Link>}
        </>
      );
    }
    if (l.status === 'duplicate') {
      return <><span className="badge-muted">{t('intake.is.duplicate').replace('{f}', l.duplicate_file)}</span>{l.duplicate_doc && l.duplicate_doc !== docID && <> <Link to={`${base}/intake/${l.duplicate_doc}`}>↗</Link></>}</>;
    }
    if (l.status === 'skipped') return <span className="badge-muted">{t('intake.is.skipped')}</span>;

    const splits = l.splits ?? [];
    const settle = l.settle ?? [];
    const toggle = () => setOpen((o) => (o === l.id ? '' : l.id));
    const account = accountOptions.find((a) => a.value === l.account_code)?.label ?? l.account_code;
    const docs = [settle.map((s) => s.number).join(', '), names[l.party_id]].filter(Boolean).join(' · ');
    if (!editable) return <>{t(`intake.kind.${l.action}`)} · {splits.length > 0 ? t('intake.nSplits').replace('{n}', String(splits.length)) : account || docs}</>;
    return (
      <div className="ik-booking">
        <select value={l.action} aria-label={t('intake.booking')} onChange={(e) => {
          const action = e.target.value as LineAction;
          edit(l, { action }).then((ok) => { if (ok && ['receipt', 'payment', 'deposit'].includes(action)) setOpen(l.id); });
        }}>
          {kinds(l).map((k) => <option key={k} value={k}>{t(`intake.kind.${k}`)}</option>)}
        </select>
        {l.action === 'entry' && (splits.length > 0
          ? <button type="button" className="link" onClick={toggle}>{t('intake.nSplits').replace('{n}', String(splits.length))}</button>
          : (
            <>
              <Combobox value={l.account_code} options={accountOptions} placeholder={t('intake.pickAccount')} ariaLabel={t('ledger.account')} arrowOpens={false}
                onChange={(v) => { if (v !== l.account_code) edit(l, { account_code: v }); }} />
              {taxes.length > 0 && (
                <div className="ik-tax"><Combobox value={l.tax_code} options={taxes} emptyLabel={t('intake.noTax')} placeholder={t('intake.noTax')} ariaLabel={t('doc.tax')} arrowOpens={false}
                  onChange={(v) => { if (v !== l.tax_code) edit(l, { tax_code: v }); }} /></div>
              )}
            </>
          ))}
        {(l.action === 'receipt' || l.action === 'payment') && <button type="button" className="link" onClick={toggle}>{docs || t('intake.pickDocs')}</button>}
        {l.action === 'deposit' && (
          <button type="button" className="link" onClick={toggle}>
            {(l.receipt_lines ?? []).length > 0 ? t('intake.nReceipts').replace('{n}', String(l.receipt_lines!.length)) : t('intake.pickReceipts')}
          </button>
        )}
        {l.action === 'transfer' && (
          <select value={l.other_account_id} aria-label={t('intake.pickOther')} onChange={(e) => edit(l, { other_account_id: e.target.value })}>
            <option value="">{t('intake.pickOther')}</option>
            {banks.filter((b) => b.id !== r?.account_id && (b.id === l.other_account_id || (b.is_active && b.currency === r?.account?.currency)))
              .map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}
          </select>
        )}
      </div>
    );
  }

  /** Why the line is not ticked, or could not be posted. */
  function notes(l: IntakeLine) {
    if (l.status !== 'pending') return null;
    // What concerns the whole statement is said once, above the table.
    const why = (l.reasons ?? []).filter((x) => !['balance_off', 'currency_mismatch', 'no_bank_account'].includes(x));
    return (
      <div className="ik-notes">
        {l.suggested_by && !why.includes('no_account') && <span className="ik-by">{t(`intake.by.${l.suggested_by}` as TKey)}</span>}
        {why.map((x) => <span key={x} className="ik-why">{t(`intake.why.${x}` as TKey)}</span>)}
        {l.error_code && <span className="ar-late">{friendlyError({ code: l.error_code, message: l.error_text }) || l.error_text}</span>}
      </div>
    );
  }

  const visual = !!r && isVisual(r);
  const moves = lines.reduce((s, l) => s + toUnits(l.amount), 0n);
  const diff = r?.difference == null ? null : toUnits(r.difference);
  const tabs = (['all', 'check', 'ready', 'known', 'posted'] as Tab[]).map((id) => ({ id, label: t(`intake.tab.${id}`), count: lines.filter(inTab[id]).length }));

  return (
    <div className="page">
      <main className="content ik-review">
        <header className="page-head">
          <Link to={`${base}/intake`} className="back-link"><ArrowLeft size={16} /> {t('intake.title')}</Link>
          <h1>{r?.file_name}</h1>
          <div className="grow" />
          {r && visual && (
            <button type="button" className="act" aria-pressed={!hide} onClick={() => setHide(!hide)}>
              <PanelLeft size={14} /> {t(hide ? 'intake.showOriginal' : 'intake.hideOriginal')}
            </button>
          )}
          {r && <a className="act" href={intakeFileURL(companyID, docID, true)} title={t('intake.download')} aria-label={t('intake.download')}><Download size={14} /></a>}
          {editable && r?.source === 'csv' && posted === 0 && (r.rows ?? []).length > 0 && (
            <button type="button" className="act" onClick={() => setColumns(!columns)}><Columns3 size={14} /> {t('intake.columns')}</button>
          )}
          {canEdit && posted === 0 && (reviewing || status === 'failed') && (
            <button type="button" className="act" title={t('intake.retry')} aria-label={t('intake.retry')} onClick={retry}><RefreshCw size={14} /></button>
          )}
          {canEdit && r && posted === 0 && status !== 'reading' && (
            <button type="button" className="act danger" title={t('intake.discard')} aria-label={t('intake.discard')} onClick={discard}><Trash2 size={14} /></button>
          )}
          {editable && posted > 0 && <button type="button" className="act" onClick={() => undo()}><Undo2 size={14} /> {t('intake.undoAll')}</button>}
        </header>
        <LoadProblem of={needs} />
        {error && <MessageBar key={error} tone="error" onDismiss={() => setError('')}>{error}</MessageBar>}
        {status && isReading(status) && <MessageBar tone="info"><span className="ik-reading">{t('intake.readingNow')}</span></MessageBar>}
        {r && r.error_code && !isReading(r.status) && (
          <MessageBar tone={r.status === 'failed' ? 'error' : 'warning'} dismissible={false}>
            {friendlyError({ code: r.error_code, message: r.error_detail }) || r.error_detail}
          </MessageBar>
        )}
        {r && canEdit && visual && lines.length === 0 && (status === 'failed' || reviewing) && (
          <p><button type="button" className="link" onClick={() => onBill().catch((e) => setError(message(e)))}>{t('intake.asBill')}</button></p>
        )}
        {r && canEdit && (status === 'mapping' || columns) && (
          <IntakeColumns key={docID + r.status} rows={r.rows ?? []} layout={r.layout} busy={busy}
            onSave={(l) => again(() => setIntakeLayout(companyID, docID, l))} onClose={status === 'mapping' ? undefined : () => setColumns(false)} />
        )}

        {r && (reviewing || visual) && (
          <div className={`ik-split${visual && !hide ? ' both' : ''}`}>
            {visual && !hide && <IntakeOriginal companyID={companyID} doc={r} page={page} />}
            {reviewing && (
              <section className="ik-main">
                <div className="card ik-head">
                  <label>{t('intake.account')}
                    <select value={r.account_id} disabled={!editable || posted > 0} className={r.account_id ? '' : 'invalid'}
                      onChange={(e) => run(() => setIntakeHeader(companyID, docID, { account_id: e.target.value }))}>
                      <option value="" disabled>{t('intake.chooseAccount')}</option>
                      {banks.filter((b) => b.is_active || b.id === r.account_id).map((b) => <option key={b.id} value={b.id}>{b.name} · {b.currency}</option>)}
                    </select>
                    <small>{(r.bank_name || r.account_hint) && `${t('intake.onStatement')} ${[r.bank_name, r.account_hint && `…${r.account_hint}`, r.currency].filter(Boolean).join(' ')}`}</small>
                  </label>
                  {r.period_start && <div className="ik-fact"><span>{t('intake.period')}</span><b>{r.period_start} – {r.period_end}</b></div>}
                  <BalanceField label={t(card ? 'intake.openingOwed' : 'intake.opening')} value={r.opening} owed={card} disabled={!editable} onSave={(opening) => run(() => setIntakeHeader(companyID, docID, { opening }))} />
                  <div className="ik-fact num"><span>{t('intake.moves')}</span><b>{fmtUnits(card ? -moves : moves)}</b></div>
                  <BalanceField label={t(card ? 'intake.closingOwed' : 'intake.closing')} value={r.closing} owed={card} disabled={!editable} onSave={(closing) => run(() => setIntakeHeader(companyID, docID, { closing }))} />
                  <div className="ik-fact">
                    <span className={diff === null ? 'badge-muted' : diff === 0n ? 'badge-ok' : 'badge-bad'}>
                      {diff === null ? t('intake.unknown') : diff === 0n ? t('intake.balanced') : t('intake.off').replace('{n}', fmtUnits(diff < 0n ? -diff : diff))}
                    </span>
                  </div>
                </div>
                {!r.account_id && <MessageBar tone="warning">{t('intake.needAccount')}</MessageBar>}
                {(r.warnings ?? []).map((w) => <MessageBar key={w} tone="warning">{t(`intake.warn.${w}` as TKey)}</MessageBar>)}

                <div className="card ik-table">
                  <div className="ik-tabs">
                    <Tabs tabs={tabs} value={tab} onChange={(id) => setTab(id as Tab)} ariaLabel={t('intake.lines')} />
                    <span className="muted small">{t('intake.keys')}</span>
                  </div>
                  <div className="ik-scroll" id={`ui-tabpanel-${tab}`} role="tabpanel">
                    <table className="report ik-lines">
                      <thead>
                        <tr>
                          <th className="ar-check">
                            {editable && <input type="checkbox" checked={allTicked} disabled={tickable.length === 0} aria-label={t('intake.tickAll')} title={t('intake.tickAll')}
                              onChange={() => tick(tickable.filter((l) => l.ticked === allTicked).map((l) => l.id), !allTicked)} />}
                          </th>
                          <th>{t('intake.date')}</th><th>{t('intake.desc')}</th><th className="num">{t('intake.amount')}</th><th>{t('intake.booking')}</th><th />
                        </tr>
                      </thead>
                      <tbody>
                        {list.length === 0 && <tr><td colSpan={6} className="muted">{t('intake.nothing')}</td></tr>}
                        {list.map((l, i) => (
                          <Fragment key={l.id}>
                            <tr id={`ik-${l.id}`} className={`ik-line ${l.status}${l.id === current ? ' current' : ''}`}
                              tabIndex={l.id === current || (i === 0 && !list.some((x) => x.id === current)) ? 0 : -1}
                              onFocus={() => choose(l)} onKeyDown={(e) => onRowKey(e, l)}>
                              <td className="ar-check">
                                {l.status === 'pending' && <input type="checkbox" checked={l.ticked && bookable(l)} disabled={!editable || !bookable(l)}
                                  aria-label={`${l.date} ${l.description} ${amt(l.amount)}`} onChange={(e) => tick([l.id], e.target.checked)} />}
                              </td>
                              <td className="nowrap">{l.date}</td>
                              <td className="ik-desc">{l.description}{l.cheque_no && <span className="muted"> · {t('intake.cheque').replace('{n}', l.cheque_no)}</span>}{notes(l)}</td>
                              <td className={`num nowrap${toUnits(l.amount) > 0n ? ' rv-gain' : ''}`}>{amt(l.amount)}</td>
                              <td className="ik-as">{booking(l)}</td>
                              <td className="ik-more">
                                {editable && (l.status === 'posted'
                                  ? <button type="button" className="ghost" title={t('intake.undoOne')} aria-label={`${t('intake.undoOne')} ${l.description}`} onClick={() => undo(l)}><Undo2 size={14} /></button>
                                  : (
                                    <button type="button" className="ghost" aria-expanded={open === l.id} title={t('intake.details')} aria-label={`${t('intake.details')} ${l.description}`}
                                      onClick={() => setOpen(open === l.id ? '' : l.id)}>
                                      {open === l.id ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                                    </button>
                                  ))}
                              </td>
                            </tr>
                            {open === l.id && editable && l.status !== 'posted' && (
                              <tr className="ik-open">
                                <td colSpan={6}>
                                  <IntakeLineEditor key={[l.date, l.description, l.amount, l.edited].join('|')} companyID={companyID} line={l} accounts={accountOptions} taxes={taxes}
                                    parties={toUnits(l.amount) > 0n ? sides.in : sides.out} busy={busy} onEdit={(e) => edit(l, e)}
                                    onDelete={() => { setOpen(''); run(() => deleteIntakeLine(companyID, l.id)); }}
                                    onClose={() => { setOpen(''); document.getElementById(`ik-${l.id}`)?.focus(); }} />
                                </td>
                              </tr>
                            )}
                          </Fragment>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  {editable && (adding
                    ? <AddLine date={lines[lines.length - 1]?.date ?? r.period_end} onAdd={(l) => run(() => addIntakeLine(companyID, docID, l))} onClose={() => setAdding(false)} />
                    : <button type="button" className="link ik-plus" onClick={() => setAdding(true)}><Plus size={14} /> {t('intake.addLine')}</button>)}
                </div>

                {editable && (
                  <div className="ik-post">
                    <span>{t('intake.sum').replace('{n}', String(ticked.length)).replace('{i}', fmtUnits(total(1))).replace('{o}', fmtUnits(-total(-1)))}</span>
                    <button type="button" className="primary" disabled={ticked.length === 0 || posting || !allReady(needs)} onClick={post}>
                      {t(posting ? 'intake.posting' : 'intake.post')}{ticked.length > 0 && !posting && ` (${ticked.length})`}
                    </button>
                  </div>
                )}
              </section>
            )}
          </div>
        )}
      </main>
    </div>
  );
}
