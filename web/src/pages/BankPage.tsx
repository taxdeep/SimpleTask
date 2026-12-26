import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  bankRegister,
  createBankAccount,
  listUndeposited,
  postBankDeposit,
  deactivateBankAccount,
  isConflict,
  listBankAccounts,
  reactivateBankAccount,
  updateBankAccount,
  voidBankTransaction,
  listTaxCodes,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import type { BankAccount, RegisterLine, UndepositedItem } from '../lib/types';
import BankEntry from '../components/BankEntry';
import EditConflict from '../components/EditConflict';
import LoadProblem from '../components/LoadProblem';
import { entryNo, MODULE_LABEL, sourceNo } from '../lib/journal';
import { useCompanyCurrencies } from '../lib/currencies';
import { parseMoney } from '../lib/calc';
import { useIdemKey } from '../lib/idempotency';
import { useLatest } from '../lib/latest';
import { useRefreshOnFocus } from '../lib/refresh';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { differs, useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { allReady, useNeeded } from '../lib/needed';
import type { TaxCode } from '../lib/api';
import { confirm } from '../ui';
import { useCreateIntent } from '../lib/createIntent';
import { lastBankKey } from '../components/CreateMenu';
import ChequeTag from '../components/ChequeTag';
import { useChequeBooks } from '../lib/cheques';
import { setItem } from '../lib/storage';

const money = (s: string) => fmtUnits(toUnits(s));

const isCard = (a?: BankAccount) => a?.kind === 'credit_card';
/** A balance as the screens show it: a card's is the amount owed (ledger-signed balances are < 0 while owed). */
const shownBalance = (a: BankAccount, s: string) => fmtUnits(isCard(a) ? -toUnits(s) : toUnits(s));

/** An account as its edit form starts: name, number, credit limit, statement day. */
const editOf = (a: BankAccount) => [
  a.name, a.account_number,
  toUnits(a.credit_limit || '0') !== 0n ? plainUnits(toUnits(a.credit_limit)) : '',
  a.statement_day ? String(a.statement_day) : '',
];

/**
 * Bank: the account list on the left; on the right the selected account with
 * its register (every ledger line on the account, running balance, cleared
 * status, void) and the batch entry grid.
 */
export default function BankPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  // ?account=<id> (from the global search) preselects a bank account.
  const [params] = useSearchParams();
  const wantedId = params.get('account') ?? '';
  const [selectedId, setSelectedId] = useState(wantedId);
  const [tab, setTab] = useState<'register' | 'add' | 'deposit'>('register');
  const [addMode, setAddMode] = useState<'batch' | 'split'>('batch');
  const [register, setRegister] = useState<RegisterLine[]>([]);
  const [regLoading, setRegLoading] = useState(false);
  // Chart of accounts, for the counter-account picker.
  const chart = useChartAccounts(companyID);
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);

  // new account form (collapsed until asked for)
  const [showNew, setShowNew] = useState(false);
  const [accName, setAccName] = useState('');
  const [accNo, setAccNo] = useState('');
  const cur = useCompanyCurrencies(companyID);
  const needs = [chart, cur, taxes];
  const [accCur, setAccCur] = useState('');
  const [opening, setOpening] = useState('0.00');
  const [openingDate, setOpeningDate] = useState('');
  const [accKind, setAccKind] = useState<'bank' | 'credit_card'>('bank');
  const [accLimit, setAccLimit] = useState('');
  const [accDay, setAccDay] = useState('');
  const [newError, setNewError] = useState('');

  // edit selected account
  const [editing, setEditing] = useState(false);
  const [editName, setEditName] = useState('');
  const [editNo, setEditNo] = useState('');
  const [editLimit, setEditLimit] = useState('');
  const [editDay, setEditDay] = useState('');
  /** The account as the edit started from; it is read again meanwhile. */
  const [editFrom, setEditFrom] = useState<BankAccount | null>(null);
  /** Somebody else saved the account being edited. */
  const [conflict, setConflict] = useState(false);

  const { books, reload: reloadBooks } = useChequeBooks(companyID);
  // Entering transactions: every account opened for it keeps its own draft.
  const [entering, setEntering] = useState<string[]>([]);
  const [drafts, setDrafts] = useState<Record<string, boolean>>({});
  const onDraft = useCallback((id: string, has: boolean) => setDrafts((d) => ({ ...d, [id]: has })), []);
  useEffect(() => {
    if (tab === 'add' && selectedId) setEntering((l) => (l.includes(selectedId) ? l : [...l, selectedId]));
  }, [tab, selectedId]);

  // bank deposit of undeposited receipts
  const [undeposited, setUndeposited] = useState<UndepositedItem[]>([]);
  const [depPick, setDepPick] = useState<Set<string>>(new Set());
  const [depDate, setDepDate] = useState(() => todayStr());
  const [depDesc, setDepDesc] = useState('');
  const [depRef, setDepRef] = useState('');
  const depKey = useIdemKey('bank-deposit');

  const selected = accounts.find((a) => a.id === selectedId);
  useLeaveGuard(Object.values(drafts).some(Boolean) || depPick.size > 0 || !!depDesc || !!depRef
    || (showNew && !!(accName || accNo || accLimit || accDay || openingDate || opening !== '0.00'))
    || (editing && !!editFrom && differs([editName, editNo, editLimit, editDay], editOf(editFrom))));

  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  const fail = (e: unknown, fallback: string) => setError(e instanceof Error ? e.message : fallback);

  async function refresh(): Promise<BankAccount[] | undefined> {
    try {
      const list = await listBankAccounts(companyID, true);
      setAccounts(list);
      // Default to the first active account, also when ?account= names an unknown one.
      if (list.length > 0 && !list.some((a) => a.id === selectedId)) {
        setSelectedId((list.find((a) => a.is_active) ?? list[0]).id);
      }
      return list;
    } catch (e) {
      fail(e, t('common.loadFailed'));
    }
  }

  // The register always belongs to the account on screen: an answer that
  // comes after another account was picked is dropped.
  const latest = useLatest();
  const onScreen = useRef(selectedId);
  onScreen.current = selectedId;
  async function loadRegister() {
    const live = latest();
    setRegLoading(true);
    try {
      const lines = await bankRegister(companyID, onScreen.current);
      if (live()) setRegister(lines);
    } catch (e) {
      if (!live()) return;
      setRegister([]);
      fail(e, t('common.loadFailed'));
    } finally {
      if (live()) setRegLoading(false);
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // Back after a while: what others posted since. Ticked receipts stay ticked.
  useRefreshOnFocus(async () => {
    if (busy) return;
    const live = latest();
    const id = onScreen.current;
    try {
      const [list, lines, waiting] = await Promise.all([
        listBankAccounts(companyID, true), id ? bankRegister(companyID, id) : [], tab === 'deposit' ? listUndeposited(companyID) : null,
      ]);
      if (!live() || id !== onScreen.current) return;
      setAccounts(list);
      setRegister(lines);
      if (waiting) {
        setUndeposited(waiting);
        setDepPick((p) => new Set(waiting.filter((x) => p.has(x.line_id)).map((x) => x.line_id)));
      }
      chart.reload();
      reloadBooks();
    } catch {
      // What is there stays.
    }
  });

  useEffect(() => {
    if (wantedId) setSelectedId(wantedId);
  }, [wantedId]);

  // The "＋ New" menu prefers the account last opened here.
  useEffect(() => {
    if (selectedId) setItem(lastBankKey(companyID), selectedId);
  }, [companyID, selectedId]);

  // "＋ New" menu: open the asked-for form.
  useCreateIntent(['bank_account', 'bank_tx', 'deposit'], (n) => {
    if (n === 'bank_account') setShowNew(true);
    else if (n === 'deposit') setTab('deposit');
    else {
      setTab('add');
      setAddMode('batch');
    }
  });

  async function loadUndeposited() {
    try {
      setUndeposited(await listUndeposited(companyID));
      setDepPick(new Set());
    } catch (e) {
      fail(e, t('common.loadFailed'));
    }
  }

  useEffect(() => {
    if (tab === 'deposit') loadUndeposited();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, selectedId]);

  useEffect(() => {
    setEditing(false);
    setRegister([]);
    if (selectedId) loadRegister();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId]);

  const card = isCard(selected);
  const activeBanks = accounts.filter((a) => a.is_active && !isCard(a));
  const activeCards = accounts.filter((a) => a.is_active && isCard(a));
  const inactive = accounts.filter((a) => !a.is_active);
  // Column labels: a card's debits are payments / credits, its credits charges.
  const inLabel = card ? t('card.payment') : t('bank.deposit');
  const outLabel = card ? t('card.charge') : t('bank.withdraw');

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    const owed = accKind === 'credit_card';
    const start = opening.trim() ? parseMoney(opening) : 0n;
    const limit = owed && accLimit.trim() ? parseMoney(accLimit) : 0n;
    if (start === null || limit === null) {
      setNewError(t('bank.err.notAmount').replace('{f}', start !== null ? t('card.limit') : t(owed ? 'card.openingOwed' : 'bank.opening')));
      return;
    }
    setNewError('');
    setBusy(true);
    try {
      const acc = await createBankAccount(companyID, {
        name: accName, account_number: accNo, currency: accCur || cur.base,
        // Ledger-signed: what a card owes is a credit.
        opening_balance: plainUnits(owed ? -start : start),
        opening_date: openingDate || undefined,
        kind: accKind,
        credit_limit: limit ? plainUnits(limit) : undefined,
        statement_day: owed && accDay ? Number(accDay) : undefined,
      });
      setAccName(''); setAccNo(''); setOpening('0.00'); setOpeningDate(''); setAccLimit(''); setAccDay('');
      setShowNew(false);
      setOk((owed ? t('card.addCard') : t('bank.addAccount')) + ' ✓');
      await refresh();
      if (acc.id) setSelectedId(acc.id);
    } catch (err) {
      await refresh(); // it may have been added
      setNewError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function startEdit(a = selected) {
    if (!a) return;
    const [name, no, limit, day] = editOf(a);
    setEditFrom(a);
    setConflict(false);
    setEditName(name);
    setEditNo(no);
    setEditLimit(limit);
    setEditDay(day);
    setEditing(true);
  }

  async function handleSaveEdit(e: FormEvent) {
    e.preventDefault();
    if (!selected || !editFrom) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await updateBankAccount(companyID, selected.id, {
        name: editName, account_number: editNo, version: editFrom.version,
        ...(card ? { credit_limit: editLimit || '0', statement_day: editDay ? Number(editDay) : 0 } : {}),
      });
      setEditing(false);
      setOk(t('bank.saved'));
      await refresh();
    } catch (err) {
      await refresh();
      if (isConflict(err)) setConflict(true);
      else fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function setActive(a: BankAccount, on: boolean) {
    if (!on && !(await confirm({ title: `${t('bank.deactivate')} · ${a.name}`, body: t('bank.deactivateConfirm').replace('{name}', a.name), confirmLabel: t('bank.deactivate'), danger: true }))) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      if (on) await reactivateBankAccount(companyID, a.id);
      else await deactivateBankAccount(companyID, a.id);
      setOk(on ? t('bank.reactivated') : t('bank.deactivated'));
      if (!on) setTab('register');
      await refresh();
    } catch (err) {
      await refresh(); // it may have been done all the same
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleVoid(l: RegisterLine) {
    const label = `${l.date} ${l.memo || ''} ${money(toUnits(l.deposit) > 0n ? l.deposit : l.withdrawal)}`.trim();
    if (!(await confirm({ title: t('bank.voidAction'), body: t('bank.voidConfirm').replace('{tx}', label), confirmLabel: t('bank.voidAction'), danger: true }))) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await voidBankTransaction(companyID, l.tx_id);
      setOk(t('bank.voided'));
      await Promise.all([refresh(), loadRegister()]);
    } catch (err) {
      await Promise.all([refresh(), loadRegister()]);
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  /** Everything entered for an account was posted: show it in the register, unless another account is open by now. */
  function entryPosted(accountID: string, message: string) {
    setOk(message);
    reloadBooks();
    refresh();
    if (accountID !== onScreen.current) return;
    setTab('register');
    loadRegister();
  }
  function entryFailed(accountID: string) {
    reloadBooks();
    refresh();
    if (accountID === onScreen.current) loadRegister();
  }

  /** Deposit the ticked receipts in one amount. */
  async function handleDeposit(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    if (busy) return;
    if (depPick.size === 0) {
      setError(t('deposit.pickSome'));
      return;
    }
    setBusy(true);
    try {
      const res = await postBankDeposit(companyID, {
        account_id: selectedId, date: depDate, line_ids: [...depPick],
        description: depDesc || t('deposit.defaultDesc').replace('{n}', String(depPick.size)), reference: depRef || undefined,
        idempotency_key: depKey.current,
      });
      depKey.renew();
      setOk(`${t('deposit.done').replace('{amt}', money(res.amount)).replace('{n}', String(depPick.size))} · ${res.doc_no}`);
      setDepDesc(''); setDepRef(''); setDepPick(new Set());
      setTab('register');
      await Promise.all([refresh(), loadRegister()]);
    } catch (err) {
      await Promise.all([refresh(), loadRegister()]);
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  const depItems = undeposited.filter((it) => it.currency === selected?.currency);
  const depOther = undeposited.length - depItems.length;
  const depTotal = depItems.filter((it) => depPick.has(it.line_id)).reduce((sum, it) => sum + toUnits(it.amount), 0n);

  // The counter account takes the bank account's currency: a base account,
  // or a foreign one in the same currency; never the bank account itself.
  const counterOptions = useMemo(() => postableOptions(
    chart.accounts.filter((a) => a.code !== selected?.gl_code),
    { currency: selected?.currency || cur.base, base: cur.base },
  ), [chart.accounts, selected?.gl_code, selected?.currency, cur.base]);

  function sourceLabel(l: RegisterLine): string {
    if (l.tx_kind === 'transfer') return t('bank.kind.transfer');
    if (l.tx_kind === 'deposit') return t('bank.kind.deposit');
    if (l.source === 'gl' || l.source === '') {
      if (l.entry_type === 'reversal') return t('journal.src.reversal');
      return t('journal.src.manual');
    }
    const key = MODULE_LABEL[l.source];
    return key ? t(key) : l.source;
  }

  const accountRow = (a: BankAccount) => (
    <button
      key={a.id}
      className={`bank-row ${a.id === selectedId ? 'active' : ''} ${a.is_active ? '' : 'inactive'}`}
      onClick={() => { setSelectedId(a.id); setError(''); setOk(''); }}
      type="button"
    >
      <div>
        <strong>{a.name}</strong>
        {drafts[a.id] && <span className="bank-draft" title={t('bank.draft')} aria-label={t('bank.draft')}>●</span>}
        <span className="muted">{[a.gl_code, a.account_number, a.currency].filter(Boolean).join(' · ')}</span>
      </div>
      <b>{shownBalance(a, a.balance)}</b>
    </button>
  );

  return (
    <div className="page">
      <main className="content bank-layout">
        {/* ── Left: accounts ─────────────────────────────────────────── */}
        <aside className="bank-side">
          <section className="card">
            <div className="list-head">
              <h2>{t('bank.account')}</h2>
              <button className="ghost small" type="button" onClick={() => setShowNew((v) => !v)}>
                {showNew ? t('common.cancel') : `+ ${t('bank.addAccount')}`}
              </button>
            </div>

            {showNew && (
              <form onSubmit={handleCreateAccount} className="bank-new" data-create="bank_account">
                <label>
                  {t('card.kind')}
                  <select value={accKind} onChange={(e) => setAccKind(e.target.value as 'bank' | 'credit_card')}>
                    <option value="bank">{t('card.kindBank')}</option>
                    <option value="credit_card">{t('card.kindCard')}</option>
                  </select>
                </label>
                <label>
                  {t('bank.name')}
                  <input value={accName} onChange={(e) => setAccName(e.target.value)} required placeholder={t('bank.name')} />
                </label>
                <label>
                  {accKind === 'credit_card' ? t('card.number') : t('bank.number')}
                  <input value={accNo} onChange={(e) => setAccNo(e.target.value)} />
                </label>
                {accKind === 'credit_card' && (
                  <div className="form-row">
                    <label className="grow">
                      {t('card.limit')}
                      <input className="num" value={accLimit} onChange={(e) => setAccLimit(e.target.value)} placeholder="0.00" inputMode="decimal" />
                    </label>
                    <label>
                      {t('card.statementDay')}
                      <input className="w-90" type="number" min={1} max={31} value={accDay} onChange={(e) => setAccDay(e.target.value)} />
                    </label>
                  </div>
                )}
                <div className="form-row">
                  <label>
                    {t('bank.currency')}
                    <select value={accCur || cur.base} onChange={(e) => setAccCur(e.target.value)} className="w-90">
                      {cur.codes.map((c) => <option key={c} value={c}>{c}</option>)}
                    </select>
                  </label>
                  <label className="grow">
                    {accKind === 'credit_card' ? t('card.openingOwed') : t('bank.opening')}
                    <input value={opening} onChange={(e) => setOpening(e.target.value)} />
                  </label>
                </div>
                <label>
                  {t('bank.openingDate')}
                  <input type="date" value={openingDate} onChange={(e) => setOpeningDate(e.target.value)} />
                  <span className="muted small">{t('bank.openingDateHint')}</span>
                </label>
                {newError && <div className="error" role="alert">{newError}</div>}
                <button className="primary" type="submit" disabled={busy || !cur.ready}>{accKind === 'credit_card' ? t('card.addCard') : t('bank.addAccount')}</button>
              </form>
            )}

            {activeBanks.length === 0 && <p className="muted">{t('bank.empty')}</p>}
            {activeBanks.map(accountRow)}
            <h3 className="bank-side-sub">{t('card.section')}</h3>
            {activeCards.length === 0 && <p className="muted small">{t('card.empty')}</p>}
            {activeCards.map(accountRow)}
            {inactive.length > 0 && (
              <details className="bank-inactive" open={inactive.some((a) => a.id === selectedId)}>
                <summary className="muted small">{t('bank.inactiveList').replace('{n}', String(inactive.length))}</summary>
                {inactive.map(accountRow)}
              </details>
            )}
          </section>
        </aside>

        {/* ── Right: the selected account ────────────────────────────── */}
        <section className="card bank-main">
          {!selected ? (
            <p className="muted">{t('bank.select')}</p>
          ) : (
            <>
              {editing && conflict && <EditConflict onLoad={async () => {
                const a = (await refresh())?.find((x) => x.id === editFrom?.id);
                if (a) startEdit(a);
              }} />}
              <div className="bank-head">
                {editing ? (
                  <form onSubmit={handleSaveEdit} className="form-row bank-edit">
                    <label className="grow">
                      {t('bank.name')}
                      <input value={editName} onChange={(e) => setEditName(e.target.value)} required autoFocus />
                    </label>
                    <label>
                      {card ? t('card.number') : t('bank.number')}
                      <input value={editNo} onChange={(e) => setEditNo(e.target.value)} />
                    </label>
                    {card && (
                      <>
                        <label>
                          {t('card.limit')}
                          <input className="num bank-limit" value={editLimit} onChange={(e) => setEditLimit(e.target.value)} placeholder="0.00" inputMode="decimal" />
                        </label>
                        <label>
                          {t('card.statementDay')}
                          <input className="w-90" type="number" min={1} max={31} value={editDay} onChange={(e) => setEditDay(e.target.value)} />
                        </label>
                      </>
                    )}
                    <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
                    <button className="ghost" type="button" onClick={() => setEditing(false)}>{t('common.cancel')}</button>
                  </form>
                ) : (
                  <div>
                    <h2>
                      {selected.name}{' '}
                      {!selected.is_active && <span className="badge-muted">{t('bank.inactive')}</span>}
                    </h2>
                    <span className="muted small">
                      {[
                        card ? t('card.kindCard') : '',
                        `${t('bank.glAccount')} ${selected.gl_code}`, selected.account_number, selected.currency,
                        card && selected.statement_day ? t('card.statementDayShort').replace('{d}', String(selected.statement_day)) : '',
                      ].filter(Boolean).join(' · ')}
                    </span>
                  </div>
                )}
                <div className="bank-balance">
                  <span className="muted small">{card ? t('card.owed') : t('bank.balance')}</span>
                  <b>{shownBalance(selected, selected.balance)} {selected.currency}</b>
                  {card && toUnits(selected.credit_limit || '0') > 0n && (() => {
                    const avail = toUnits(selected.credit_limit) + toUnits(selected.balance);
                    return (
                      <span className={`small ${avail < 0n ? 'neg' : 'muted'}`}>
                        {avail < 0n ? t('card.overLimit') : `${t('card.available')} ${fmtUnits(avail)}`}
                        {' / '}{t('card.limit')} {money(selected.credit_limit)}
                      </span>
                    );
                  })()}
                </div>
              </div>

              <div className="bank-actions">
                <div className="report-tabs">
                  <button type="button" className={`pill ${tab === 'register' ? 'active' : ''}`} onClick={() => setTab('register')}>
                    {t('bank.register')}
                  </button>
                  {selected.is_active && (
                    <button type="button" className={`pill ${tab === 'add' ? 'active' : ''}`} onClick={() => setTab('add')}>
                      {t('bank.addTx')}
                    </button>
                  )}
                  {selected.is_active && !card && (
                    <button type="button" className={`pill ${tab === 'deposit' ? 'active' : ''}`} onClick={() => setTab('deposit')}>
                      {t('deposit.tab')}
                    </button>
                  )}
                  {selected.is_active && (
                    <Link to={`/c/${companyID}/bank/transfer?${card ? 'to' : 'from'}=${encodeURIComponent(selected.id)}`} className="pill">
                      {card ? t('card.pay') : t('nav.transfer')} »
                    </Link>
                  )}
                  <Link to={`/c/${companyID}/reconcile?account=${encodeURIComponent(selected.id)}`} className="pill">
                    {t('nav.reconcile')} »
                  </Link>
                  {!card && (
                    <Link to={`/c/${companyID}/cheques?account=${encodeURIComponent(selected.gl_code)}`} className="pill">
                      {t('nav.cheques')} »
                    </Link>
                  )}
                </div>
                {!editing && (
                  <div className="bank-acct-btns">
                    <button className="ghost small" type="button" onClick={() => startEdit()} disabled={busy}>{t('bank.edit')}</button>
                    {selected.is_active ? (
                      <button className="ghost small danger" type="button" onClick={() => setActive(selected, false)} disabled={busy}>{t('bank.deactivate')}</button>
                    ) : (
                      <button className="ghost small" type="button" onClick={() => setActive(selected, true)} disabled={busy}>{t('bank.reactivate')}</button>
                    )}
                  </div>
                )}
              </div>

              <div className="admin-msgs">
                <LoadProblem of={needs} />
                {error && <div className="error">{error}</div>}
                {ok && <div className="ok">{ok}</div>}
              </div>

              {tab === 'deposit' && selected.is_active && !card ? (
                <form onSubmit={handleDeposit} data-create="deposit">
                  <p className="muted small">{t('deposit.hint')}</p>
                  <div className="bank-register-wrap">
                    <table className="report bank-register">
                      <thead>
                        <tr>
                          <th className="check">
                            <input type="checkbox" aria-label={t('deposit.all')}
                              checked={depItems.length > 0 && depItems.every((it) => depPick.has(it.line_id))}
                              onChange={(e) => setDepPick(e.target.checked ? new Set(depItems.map((it) => it.line_id)) : new Set())} />
                          </th>
                          <th>{t('bank.date')}</th>
                          <th>{t('bank.entryNo')}</th>
                          <th>{t('journal.source')}</th>
                          <th>{t('bank.party')}</th>
                          <th>{t('bank.desc')}</th>
                          <th className="num">{t('bank.amount')}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {depItems.length === 0 && <tr><td colSpan={7} className="muted">{t('deposit.none')}</td></tr>}
                        {depItems.map((it) => (
                          <tr key={it.line_id} className={depPick.has(it.line_id) ? 'row-active' : ''}>
                            <td className="check">
                              <input type="checkbox" checked={depPick.has(it.line_id)} onChange={(e) => setDepPick((p) => {
                                const n = new Set(p);
                                if (e.target.checked) n.add(it.line_id); else n.delete(it.line_id);
                                return n;
                              })} />
                            </td>
                            <td className="nowrap">{it.date}</td>
                            <td className="nowrap">{entryNo(it)}</td>
                            <td>{MODULE_LABEL[it.source] ? t(MODULE_LABEL[it.source]) : t('journal.src.manual')}</td>
                            <td>{it.party}</td>
                            <td>{it.memo}</td>
                            <td className="num">{money(it.amount)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  {depOther > 0 && <p className="muted small">{t('deposit.otherCurrency').replace('{n}', String(depOther))}</p>}
                  <div className="form-row deposit-form">
                    <label>
                      {t('bank.date')}
                      <input type="date" value={depDate} onChange={(e) => setDepDate(e.target.value)} required />
                    </label>
                    <label className="grow">
                      {t('bank.desc')}
                      <input value={depDesc} onChange={(e) => setDepDesc(e.target.value)} placeholder={t('deposit.descPh')} />
                    </label>
                    <label>
                      {t('transfer.reference')}
                      <input value={depRef} onChange={(e) => setDepRef(e.target.value)} />
                    </label>
                    <div className="totals">
                      <span className="lbl">{t('deposit.total').replace('{n}', String(depPick.size))}</span>
                      <b>{fmtUnits(depTotal)} {selected.currency}</b>
                    </div>
                    <button className="primary" type="submit" disabled={busy || depPick.size === 0}>{t('deposit.submit')}</button>
                  </div>
                </form>
              ) : tab === 'add' && selected.is_active ? (
                <div className="report-tabs bank-add-mode">
                  <button type="button" className={`pill ${addMode === 'batch' ? 'active' : ''}`} onClick={() => setAddMode('batch')}>{t('bank.modeBatch')}</button>
                  <button type="button" className={`pill ${addMode === 'split' ? 'active' : ''}`} onClick={() => setAddMode('split')}>{t('bank.modeSplit')}</button>
                </div>
              ) : (
                <>
                  <p className="muted small">{t('bank.registerHint')}</p>
                  <div className="bank-register-wrap">
                    <table className="report bank-register">
                      <thead>
                        <tr>
                          <th>{t('bank.date')}</th>
                          <th>{t('bank.entryNo')}</th>
                          <th>{t('journal.source')}</th>
                          <th>{t('bank.party')}</th>
                          <th>{t('bank.desc')}</th>
                          <th className="num">{inLabel}</th>
                          <th className="num">{outLabel}</th>
                          <th className="num">{card ? t('card.owed') : t('bank.balance')}</th>
                          <th title={t('bank.clearedHint')}>{t('bank.cleared')}</th>
                          <th />
                        </tr>
                      </thead>
                      <tbody>
                        {!regLoading && register.length === 0 && (
                          <tr><td colSpan={10} className="muted">{t('bank.noTx')}</td></tr>
                        )}
                        {register.map((l) => {
                          const dep = toUnits(l.deposit);
                          const wd = toUnits(l.withdrawal);
                          const isVoid = l.tx_status === 'void';
                          const canVoid = selected.is_active && l.tx_id && l.tx_status === 'posted' && l.cleared !== 'R';
                          return (
                            <tr key={l.line_id} className={isVoid ? 'voided' : ''}>
                              <td className="nowrap">{l.date}</td>
                              <td className="nowrap">{entryNo(l)}</td>
                              <td className="nowrap">
                                {sourceLabel(l)}
                                {(l.doc_no || sourceNo({ source_module: l.source, source_id: l.source_id })) && <span className="muted"> {l.doc_no || sourceNo({ source_module: l.source, source_id: l.source_id })}</span>}
                              </td>
                              <td>{l.party}</td>
                              <td>
                                <ChequeTag no={l.cheque_no} />{l.memo}
                                {isVoid && <span className="badge-muted"> {t('bank.void')}</span>}
                              </td>
                              <td className="num">{dep !== 0n ? fmtUnits(dep) : ''}</td>
                              <td className="num">{wd !== 0n ? fmtUnits(wd) : ''}</td>
                              <td className="num">{shownBalance(selected, l.balance)}</td>
                              <td className="cleared-cell" title={l.cleared === 'R' ? t('bank.clearedR') : l.cleared === 'C' ? t('bank.clearedC') : ''}>
                                {l.cleared}
                              </td>
                              <td className="nowrap">
                                {canVoid && (
                                  <button className="link danger" type="button" disabled={busy} onClick={() => handleVoid(l)}>
                                    {t('bank.voidAction')}
                                  </button>
                                )}
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                </>
              )}
              {/* Hidden, not removed: each account's draft stays its own. */}
              {accounts.filter((a) => a.is_active && entering.includes(a.id)).map((a) => (
                <BankEntry key={a.id} companyID={companyID} account={a} base={cur.base} mode={addMode} shown={tab === 'add' && a.id === selectedId}
                  books={books} ready={allReady(needs)} taxCodes={taxes.data} counterOptions={a.id === selectedId ? counterOptions : []}
                  onDraft={onDraft} onStart={() => { setOk(''); setError(''); }} onPosted={entryPosted} onFailed={entryFailed} />
              ))}
            </>
          )}
        </section>
      </main>
    </div>
  );
}
