import { FormEvent, useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  bankRegister,
  createBankAccount,
  listUndeposited,
  postBankDeposit,
  deactivateBankAccount,
  listBankAccounts,
  postBankTransaction,
  reactivateBankAccount,
  updateBankAccount,
  voidBankTransaction,
  listTaxCodes,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import type { BankAccount, RegisterLine, UndepositedItem } from '../lib/types';
import { RateField, useExchangeRate } from '../components/ExchangeRate';
import LineGrid, { parseAmount } from '../components/LineGrid';
import Combobox from '../components/Combobox';
import { entryNo, MODULE_LABEL, sourceNo } from '../lib/journal';
import { useCompanyCurrencies } from '../lib/currencies';
import { taxOptions } from '../lib/partyLabel';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import type { TaxCode } from '../lib/api';
import { confirm } from '../ui';
import { useCreateIntent } from '../lib/createIntent';
import { lastBankKey } from '../components/CreateMenu';
import ChequeTag from '../components/ChequeTag';
import { nextCheque, useChequeBooks } from '../lib/cheques';
import { chequeNumbers } from '../lib/payroll';

/** One editable bank transaction line (Excel-style batch entry). */
interface DraftTx {
  id: number;
  date: string;
  desc: string;
  dir: 'in' | 'out';
  amount: string;
  counter: string;
  /** Tax code; the amount then includes the tax. */
  tax: string;
  /** Cheque number of a withdrawal. */
  cheque: string;
  /** Exchange rate of a foreign account's line; empty: the published one of the date. */
  rate: string;
}
let nextTxId = 1;
function mkTx(date: string): DraftTx {
  return { id: nextTxId++, date, desc: '', dir: 'in', amount: '', counter: '', tax: '', cheque: '', rate: '' };
}

/** One counter line of a split transaction. */
interface SplitDraft {
  id: number;
  account: string;
  memo: string;
  dir: 'in' | 'out';
  amount: string;
  tax: string;
}
function mkSplit(): SplitDraft {
  return { id: nextTxId++, account: '', memo: '', dir: 'out', amount: '', tax: '' };
}

const money = (s: string) => fmtUnits(toUnits(s));

const isCard = (a?: BankAccount) => a?.kind === 'credit_card';
/** A balance as the screens show it: a card's is the amount owed (ledger-signed balances are < 0 while owed). */
const shownBalance = (a: BankAccount, s: string) => fmtUnits(isCard(a) ? -toUnits(s) : toUnits(s));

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
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);

  // new account form (collapsed until asked for)
  const [showNew, setShowNew] = useState(false);
  const [accName, setAccName] = useState('');
  const [accNo, setAccNo] = useState('');
  const cur = useCompanyCurrencies(companyID);
  const [accCur, setAccCur] = useState('');
  const [opening, setOpening] = useState('0.00');
  const [openingDate, setOpeningDate] = useState('');
  const [accKind, setAccKind] = useState<'bank' | 'credit_card'>('bank');
  const [accLimit, setAccLimit] = useState('');
  const [accDay, setAccDay] = useState('');

  // edit selected account
  const [editing, setEditing] = useState(false);
  const [editName, setEditName] = useState('');
  const [editNo, setEditNo] = useState('');
  const [editLimit, setEditLimit] = useState('');
  const [editDay, setEditDay] = useState('');

  // new transaction batch grid
  const [txDate] = useState(() => todayStr());
  const [txLines, setTxLines] = useState<DraftTx[]>(() => [mkTx(todayStr())]);

  // split transaction: one bank line, several counter lines
  const [spDate, setSpDate] = useState(() => todayStr());
  const [spDesc, setSpDesc] = useState('');
  const [spRef, setSpRef] = useState('');
  const [spCheque, setSpCheque] = useState('');
  const { books, reload: reloadBooks } = useChequeBooks(companyID);
  const [spLines, setSpLines] = useState<SplitDraft[]>(() => [mkSplit(), mkSplit()]);

  // bank deposit of undeposited receipts
  const [undeposited, setUndeposited] = useState<UndepositedItem[]>([]);
  const [depPick, setDepPick] = useState<Set<string>>(new Set());
  const [depDate, setDepDate] = useState(() => todayStr());
  const [depDesc, setDepDesc] = useState('');
  const [depRef, setDepRef] = useState('');

  const [error, setError] = useState('');
  // A failed load shows in the page's error area instead of an empty list (A-22).
  const loadFailed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  const fail = (e: unknown, fallback: string) => setError(e instanceof Error ? e.message : fallback);

  async function refresh() {
    try {
      const list = await listBankAccounts(companyID, true);
      setAccounts(list);
      // Default to the first active account, also when ?account= names an unknown one.
      if (list.length > 0 && !list.some((a) => a.id === selectedId)) {
        setSelectedId((list.find((a) => a.is_active) ?? list[0]).id);
      }
    } catch (e) {
      fail(e, t('common.loadFailed'));
    }
  }

  async function loadRegister(accountId: string) {
    setRegLoading(true);
    try {
      setRegister(await bankRegister(companyID, accountId));
    } catch (e) {
      setRegister([]);
      fail(e, t('common.loadFailed'));
    } finally {
      setRegLoading(false);
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(loadFailed);
  }, [companyID]);

  useEffect(() => {
    if (wantedId) setSelectedId(wantedId);
  }, [wantedId]);

  // The "＋ New" menu prefers the account last opened here.
  useEffect(() => {
    if (selectedId) localStorage.setItem(lastBankKey(companyID), selectedId);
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
    if (selectedId) loadRegister(selectedId);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId]);

  const selected = accounts.find((a) => a.id === selectedId);
  const card = isCard(selected);
  const chequeNext = nextCheque(books, selected?.gl_code ?? '');
  const foreign = !!selected && !!cur.base && selected.currency !== cur.base;
  /** Where the grid shows the exchange rate, after the cheque number. */
  const rateCol = !foreign ? -1 : card ? 6 : 7;
  const spFx = useExchangeRate(companyID, selected?.currency ?? '', cur.base, spDate);
  const activeBanks = accounts.filter((a) => a.is_active && !isCard(a));
  const activeCards = accounts.filter((a) => a.is_active && isCard(a));
  const inactive = accounts.filter((a) => !a.is_active);
  // Column labels: a card's debits are payments / credits, its credits charges.
  const inLabel = card ? t('card.payment') : t('bank.deposit');
  const outLabel = card ? t('card.charge') : t('bank.withdraw');

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    setBusy(true);
    try {
      const owed = accKind === 'credit_card';
      const acc = await createBankAccount(companyID, {
        name: accName, account_number: accNo, currency: accCur || cur.base,
        // Ledger-signed: what a card owes is a credit.
        opening_balance: owed ? (-parseAmount(opening || '0')).toFixed(2) : opening,
        opening_date: openingDate || undefined,
        kind: accKind,
        credit_limit: owed ? accLimit || undefined : undefined,
        statement_day: owed && accDay ? Number(accDay) : undefined,
      });
      setAccName(''); setAccNo(''); setOpening('0.00'); setOpeningDate(''); setAccLimit(''); setAccDay('');
      setShowNew(false);
      setOk((owed ? t('card.addCard') : t('bank.addAccount')) + ' ✓');
      await refresh();
      if (acc.id) setSelectedId(acc.id);
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function startEdit() {
    if (!selected) return;
    setEditName(selected.name);
    setEditNo(selected.account_number);
    setEditLimit(toUnits(selected.credit_limit || '0') !== 0n ? plainUnits(toUnits(selected.credit_limit)) : '');
    setEditDay(selected.statement_day ? String(selected.statement_day) : '');
    setEditing(true);
  }

  async function handleSaveEdit(e: FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await updateBankAccount(companyID, selected.id, {
        name: editName, account_number: editNo,
        ...(card ? { credit_limit: editLimit || '0', statement_day: editDay ? Number(editDay) : 0 } : {}),
      });
      setEditing(false);
      setOk(t('bank.saved'));
      await refresh();
    } catch (err) {
      fail(err, t('common.actionFailed'));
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
      await Promise.all([refresh(), loadRegister(selectedId)]);
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function updateTx(id: number, patch: Partial<DraftTx>) {
    setTxLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  }

  function addTx() {
    setTxLines((ls) => [...ls, mkTx(txDate)]);
  }

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Column order matches
   * the visual grid: date, description, deposit, withdraw, counter, tax, cheque no. A
   * value in the deposit column sets dir='in'; in the withdraw column
   * dir='out'. The grid is grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setTxLines((ls) => {
      const need = startRow + data.length;
      const next = ls.slice();
      while (next.length < need) next.push(mkTx(txDate));
      data.forEach((rowVals, i) => {
        const target = next[startRow + i];
        if (!target) return;
        if (rowVals[0] !== undefined && rowVals[0].trim()) target.date = rowVals[0].trim();
        if (rowVals[1] !== undefined) target.desc = rowVals[1].trim();
        if (rowVals[2] !== undefined && rowVals[2].trim()) {
          target.dir = 'in';
          target.amount = rowVals[2].trim();
        } else if (rowVals[3] !== undefined && rowVals[3].trim()) {
          target.dir = 'out';
          target.amount = rowVals[3].trim();
        }
        if (rowVals[4] !== undefined) target.counter = rowVals[4].trim();
        if (rowVals[5] !== undefined) target.tax = rowVals[5].trim();
        const rest = rowVals.slice(6);
        if (!card && rest[0] !== undefined) target.cheque = rest.shift()!.trim();
        if (foreign && rest[0] !== undefined) target.rate = rest[0].trim();
      });
      return next;
    });
  }

  /** Fill handle (cheque numbers count up): copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    setTxLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkTx(txDate));
      for (let i = startRow + 1; i <= endRow; i++) {
        const l = next[i];
        if (col === 0) next[i] = { ...l, date: value };
        else if (col === 1) next[i] = { ...l, desc: value };
        else if (col === 2) next[i] = { ...l, dir: 'in' as const, amount: value };
        else if (col === 3) next[i] = { ...l, dir: 'out' as const, amount: value };
        else if (col === 4) next[i] = { ...l, counter: value };
        else if (col === 5) next[i] = { ...l, tax: value };
        else if (col === rateCol) next[i] = { ...l, rate: value };
        else if (col === 6) next[i] = { ...l, cheque: chequeNumbers(value, i - startRow + 1)[i - startRow] ?? '' };
      }
      return next;
    });
  }

  /** Post every non-empty line, one at a time (bank tx is per-entry). */
  async function handlePostTx(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    const valid = txLines.filter((l) => l.amount && parseAmount(l.amount) !== 0 && l.counter);
    if (valid.length === 0) {
      setError(t('bank.errEmpty'));
      return;
    }
    if (valid.some((l) => l.cheque.trim() && l.dir === 'in' && !card)) {
      setError(t('cheque.withdrawalOnly'));
      return;
    }
    if (foreign && valid.some((l) => l.rate.trim() && !(Number(l.rate) > 0))) {
      setError(t('rate.bad'));
      return;
    }
    setBusy(true);
    let done = 0;
    const numbers: string[] = [];
    const posted = new Set<number>();
    try {
      for (const l of valid) {
        const n = parseAmount(l.amount);
        const signed = l.dir === 'in' ? n.toFixed(2) : (-n).toFixed(2);
        const tx = await postBankTransaction(companyID, {
          account_id: selectedId,
          date: l.date,
          description: l.desc,
          amount: signed,
          counter_account: l.counter,
          tax_code: l.tax || undefined,
          cheque_no: (!card && l.cheque.trim()) || undefined,
          exchange_rate: (foreign && l.rate.trim()) || undefined,
          idempotency_key: `bank:web:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
        });
        posted.add(l.id);
        numbers.push(tx.doc_no);
        done++;
      }
      setTxLines([mkTx(txDate)]);
      setOk(t('bank.post') + ' ✓ ' + t('bank.postedCount').replace('{n}', String(done))
        + ` · ${numbers[0]}${done > 1 ? ` – ${numbers[done - 1]}` : ''}`);
      setTab('register');
    } catch (err) {
      // Keep only the lines that did not post, so a retry cannot double-post.
      setTxLines((ls) => {
        const left = ls.filter((l) => !posted.has(l.id));
        return left.length > 0 ? left : [mkTx(txDate)];
      });
      const why = err instanceof Error ? err.message : '';
      setError(`${t('bank.postFailedPartial').replace('{n}', String(done))}${why ? `: ${why}` : ''}`);
    } finally {
      setBusy(false);
      reloadBooks();
      if (done > 0) await Promise.all([refresh(), loadRegister(selectedId)]);
    }
  }

  /** Post a split transaction: one bank line for the signed total. */
  async function handlePostSplit(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    const valid = spLines.filter((l) => l.account && parseAmount(l.amount) !== 0);
    if (valid.length === 0) {
      setError(t('bank.errEmpty'));
      return;
    }
    if (spFx.problem) {
      setError(spFx.problem);
      return;
    }
    setBusy(true);
    try {
      await postBankTransaction(companyID, {
        account_id: selectedId,
        date: spDate,
        description: spDesc,
        amount: '',
        reference: spRef || undefined,
        cheque_no: (!card && spCheque.trim()) || undefined,
        exchange_rate: spFx.value || undefined,
        lines: valid.map((l) => {
          const n = parseAmount(l.amount);
          return { account: l.account, memo: l.memo, tax_code: l.tax || undefined, amount: (l.dir === 'in' ? n : -n).toFixed(2) };
        }),
        idempotency_key: `bank:split:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
      });
      setSpLines([mkSplit(), mkSplit()]); setSpDesc(''); setSpRef(''); setSpCheque(''); spFx.setTyped(null);
      reloadBooks();
      setOk(t('bank.splitPosted'));
      setTab('register');
      await Promise.all([refresh(), loadRegister(selectedId)]);
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  const spTotal = spLines.reduce((sum, l) => {
    const n = parseAmount(l.amount);
    return sum + (l.dir === 'in' ? n : -n);
  }, 0);

  /** Deposit the ticked receipts in one amount. */
  async function handleDeposit(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    if (depPick.size === 0) {
      setError(t('deposit.pickSome'));
      return;
    }
    setBusy(true);
    try {
      const res = await postBankDeposit(companyID, {
        account_id: selectedId, date: depDate, line_ids: [...depPick],
        description: depDesc || t('deposit.defaultDesc').replace('{n}', String(depPick.size)), reference: depRef || undefined,
        idempotency_key: `bank:deposit:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
      });
      setOk(`${t('deposit.done').replace('{amt}', money(res.amount)).replace('{n}', String(depPick.size))} · ${res.doc_no}`);
      setDepDesc(''); setDepRef('');
      setTab('register');
      await Promise.all([refresh(), loadRegister(selectedId)]);
    } catch (err) {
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
      onClick={() => setSelectedId(a.id)}
      type="button"
    >
      <div>
        <strong>{a.name}</strong>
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
                <button className="primary" type="submit" disabled={busy}>{accKind === 'credit_card' ? t('card.addCard') : t('bank.addAccount')}</button>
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
                    <button className="ghost small" type="button" onClick={startEdit} disabled={busy}>{t('bank.edit')}</button>
                    {selected.is_active ? (
                      <button className="ghost small" type="button" onClick={() => setActive(selected, false)} disabled={busy}>{t('bank.deactivate')}</button>
                    ) : (
                      <button className="ghost small" type="button" onClick={() => setActive(selected, true)} disabled={busy}>{t('bank.reactivate')}</button>
                    )}
                  </div>
                )}
              </div>

              <div className="admin-msgs">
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
                <>
                <div className="report-tabs bank-add-mode">
                  <button type="button" className={`pill ${addMode === 'batch' ? 'active' : ''}`} onClick={() => setAddMode('batch')}>{t('bank.modeBatch')}</button>
                  <button type="button" className={`pill ${addMode === 'split' ? 'active' : ''}`} onClick={() => setAddMode('split')}>{t('bank.modeSplit')}</button>
                </div>
                {addMode === 'split' ? (
                <form onSubmit={handlePostSplit}>
                  <div className="form-row">
                    <label>
                      {t('bank.date')}
                      <input type="date" value={spDate} onChange={(e) => setSpDate(e.target.value)} required />
                    </label>
                    <label className="grow">
                      {t('bank.desc')}
                      <input value={spDesc} onChange={(e) => setSpDesc(e.target.value)} />
                    </label>
                    <label>
                      {t('transfer.reference')}
                      <input value={spRef} onChange={(e) => setSpRef(e.target.value)} />
                    </label>
                    {!card && (
                      <label>
                        {t('cheque.number')}
                        <input className="w-120" value={spCheque} inputMode="numeric" autoComplete="off" placeholder={chequeNext}
                          onChange={(e) => setSpCheque(e.target.value)} />
                      </label>
                    )}
                    <RateField fx={spFx} />
                  </div>
                  <LineGrid
                    rows={spLines}
                    keyOf={(l) => String(l.id)}
                    onRemove={(idx) => setSpLines((ls) => (ls.length > 1 ? ls.filter((x) => x.id !== spLines[idx].id) : ls))}
                    onEnterNewLine={() => setSpLines((ls) => [...ls, mkSplit()])}
                    cols={[
                      {
                        title: t('bank.counter'), width: 240,
                        get: (l) => l.account,
                        render: (l) => (
                          <Combobox className="cell" arrowOpens={false} value={l.account} onChange={(v) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? { ...x, account: v } : x)))} options={counterOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
                        ),
                      },
                      { title: t('bank.lineMemo'), className: 'grow', get: (l) => l.memo, set: (l, v) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? { ...x, memo: v } : x))), kind: 'text' },
                      {
                        title: inLabel, className: 'num', width: 120,
                        get: (l) => (l.dir === 'in' ? l.amount : ''),
                        set: (l, v) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? { ...x, dir: 'in', amount: v } : x))),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: outLabel, className: 'num', width: 120,
                        get: (l) => (l.dir === 'out' ? l.amount : ''),
                        set: (l, v) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? { ...x, dir: 'out', amount: v } : x))),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: t('bank.taxCode'), width: 160,
                        get: (l) => l.tax,
                        render: (l) => (
                          <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? { ...x, tax: v } : x)))} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                        ),
                      },
                    ]}
                  />
                  <div className="entry-actions">
                    <button className="ghost" type="button" onClick={() => setSpLines((ls) => [...ls, mkSplit()])}>+ {t('doc.addLine')}</button>
                    <span className="muted small">{card ? t('card.splitHint') : t('bank.splitHint')}</span>
                    <div className="totals">
                      <span className="lbl">{card
                        ? (spTotal >= 0 ? t('card.splitCredit') : t('card.splitCharge'))
                        : (spTotal >= 0 ? t('bank.splitIn') : t('bank.splitOut'))}</span>
                      <b>{Math.abs(spTotal).toFixed(2)} {selected.currency}</b>
                    </div>
                    <button className="primary" type="submit" disabled={busy || spTotal === 0}>
                      {busy ? t('ledger.posting') : t('bank.post')}
                    </button>
                  </div>
                </form>
                ) : (
                <form onSubmit={handlePostTx} data-create="bank_tx">
                  <LineGrid
                    rows={txLines}
                    keyOf={(l) => String(l.id)}
                    onRemove={(idx) => setTxLines((ls) => (ls.length > 1 ? ls.filter((x) => x.id !== txLines[idx].id) : ls))}
                    onEnterNewLine={addTx}
                    onPasteGrid={pasteGrid}
                    onFillDown={fillDown}
                    cols={[
                      { title: t('bank.date'), width: 130, get: (l) => l.date, set: (l, v) => updateTx(l.id, { date: v }), kind: 'date' },
                      { title: t('bank.desc'), className: 'grow', get: (l) => l.desc, set: (l, v) => updateTx(l.id, { desc: v }), kind: 'text' },
                      {
                        title: inLabel, className: 'num', width: 120,
                        get: (l) => (l.dir === 'in' ? l.amount : ''),
                        set: (l, v) => updateTx(l.id, { dir: 'in', amount: v }),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: outLabel, className: 'num', width: 120,
                        get: (l) => (l.dir === 'out' ? l.amount : ''),
                        set: (l, v) => updateTx(l.id, { dir: 'out', amount: v }),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: t('bank.counter'), width: card ? 220 : 190,
                        get: (l) => l.counter,
                        render: (l) => (
                          <Combobox className="cell" arrowOpens={false} value={l.counter} onChange={(v) => updateTx(l.id, { counter: v })} options={counterOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
                        ),
                      },
                      {
                        title: t('bank.taxCode'), width: card ? 160 : 130,
                        get: (l) => l.tax,
                        render: (l) => (
                          <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => updateTx(l.id, { tax: v })} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                        ),
                      },
                      ...(card ? [] : [{ title: t('cheque.number'), width: 90, get: (l: DraftTx) => l.cheque, set: (l: DraftTx, v: string) => updateTx(l.id, { cheque: v }), kind: 'text' as const }]),
                      ...(foreign ? [{ title: t('ledger.rate'), className: 'num', width: 90, get: (l: DraftTx) => l.rate, set: (l: DraftTx, v: string) => updateTx(l.id, { rate: v }), kind: 'text' as const, placeholder: t('rate.autoShort') }] : []),
                    ]}
                  />
                  <div className="entry-actions">
                    <button className="ghost" type="button" onClick={addTx}>+ {t('doc.addLine')}</button>
                    <span className="muted small">{t('common.pasteHint')} · {t('bank.taxHint')}
                      {!card && chequeNext && ` · ${t('cheque.nextIs').replace('{no}', chequeNext)}`}
                      {foreign && ` · ${t('rate.gridHint')}`}</span>
                    <div className="totals">
                      <span className="lbl">{inLabel}</span>
                      <b>{txLines.filter((l) => l.dir === 'in').reduce((s, l) => s + parseAmount(l.amount), 0).toFixed(2)}</b>
                      <span className="lbl">{outLabel}</span>
                      <b>{txLines.filter((l) => l.dir === 'out').reduce((s, l) => s + parseAmount(l.amount), 0).toFixed(2)}</b>
                    </div>
                    <button className="primary" type="submit" disabled={busy}>
                      {busy ? t('ledger.posting') : t('bank.post')}
                    </button>
                  </div>
                </form>
                )}
                </>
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
                                  <button className="link" type="button" disabled={busy} onClick={() => handleVoid(l)}>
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
            </>
          )}
        </section>
      </main>
    </div>
  );
}
