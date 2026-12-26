import { useEffect, useMemo, useState, type FormEvent, type KeyboardEvent } from 'react';
import { postBankTransaction, type TaxCode } from '../lib/api';
import { parseMoney } from '../lib/calc';
import { nextCheque, type ChequeBook } from '../lib/cheques';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { newIdemKey, useIdemKey } from '../lib/idempotency';
import { fmtUnits, plainUnits } from '../lib/money';
import { taxOptions } from '../lib/partyLabel';
import { chequeNumbers } from '../lib/payroll';
import type { BankAccount } from '../lib/types';
import Combobox, { type ComboOption } from './Combobox';
import { RateField, useExchangeRate } from './ExchangeRate';
import LineGrid from './LineGrid';

/** One editable bank transaction line (Excel-style batch entry). */
interface DraftTx {
  id: number;
  /** Sent with the line, however often: it is recorded once. */
  key: string;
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
let nextId = 1;
const mkTx = (): DraftTx => ({
  id: nextId++, key: newIdemKey('bank'), date: todayStr(), desc: '', dir: 'in', amount: '', counter: '', tax: '', cheque: '', rate: '',
});

/** One counter line of a split transaction. */
interface SplitDraft {
  id: number;
  account: string;
  memo: string;
  dir: 'in' | 'out';
  amount: string;
  tax: string;
}
const mkSplit = (): SplitDraft => ({ id: nextId++, account: '', memo: '', dir: 'out', amount: '', tax: '' });

const filled = (...fields: string[]) => fields.some((f) => f.trim() !== '');
const txFilled = (l: DraftTx) => filled(l.desc, l.amount, l.counter, l.tax, l.cheque, l.rate);
const splitFilled = (l: SplitDraft) => filled(l.account, l.memo, l.amount, l.tax);

interface Money { dir: 'in' | 'out'; amount: string }

/**
 * The amount as it will be posted, once its cell is left: arithmetic worked
 * out, and a negative deposit (a statement's one signed column pasted there)
 * moved to the withdrawals. What cannot be read stays as it was typed.
 */
function tidy<T extends Money>(l: T): T {
  const u = parseMoney(l.amount);
  if (u === null) return l;
  if (u < 0n && l.dir === 'in') return { ...l, dir: 'out', amount: plainUnits(-u) };
  return { ...l, amount: plainUnits(u) };
}
/** The signed amount of a line; 0 for one that cannot be read. */
const signed = (l: Money) => (parseMoney(l.amount) ?? 0n) * (l.dir === 'in' ? 1n : -1n);
const sum = (ls: Money[]) => ls.reduce((s, l) => s + signed(l), 0n);

const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(s));

/** Enter moves within the grid; it never posts. */
function noEnterSubmit(e: KeyboardEvent) {
  if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT') e.preventDefault();
}

/**
 * Entering transactions of one bank account or card: several single ones in
 * a grid, or one split over several counter accounts. The page keeps one of
 * these per account, so what is typed for an account stays with it.
 */
export default function BankEntry({ companyID, account, base, shown, mode, books, ready, taxCodes, counterOptions, onDraft, onStart, onPosted, onFailed }: {
  companyID: string;
  account: BankAccount;
  base: string;
  /** Whether it is the one on screen; the others only keep their drafts. */
  shown: boolean;
  mode: 'batch' | 'split';
  books: ChequeBook[];
  /** Whether the accounts and tax codes to choose from are there. */
  ready: boolean;
  taxCodes: TaxCode[];
  counterOptions: ComboOption[];
  /** Whether something is typed that is not posted. */
  onDraft: (accountID: string, has: boolean) => void;
  /** Posting was asked for: earlier messages are over. */
  onStart: () => void;
  /** Everything was posted. */
  onPosted: (accountID: string, message: string) => void;
  /** Posting stopped; some lines, or a request without an answer, may have been recorded. */
  onFailed: (accountID: string) => void;
}) {
  const { t } = useLang();
  const card = account.kind === 'credit_card';
  const foreign = !!base && account.currency !== base;
  const [txLines, setTxLines] = useState<DraftTx[]>(() => [mkTx()]);
  const [spDate, setSpDate] = useState(todayStr);
  const [spDesc, setSpDesc] = useState('');
  const [spRef, setSpRef] = useState('');
  const [spCheque, setSpCheque] = useState('');
  const [spLines, setSpLines] = useState<SplitDraft[]>(() => [mkSplit(), mkSplit()]);
  const spKey = useIdemKey('bank-split');
  const spFx = useExchangeRate(companyID, account.currency, base, spDate);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  const chequeNext = nextCheque(books, account.gl_code);
  /** Where the grid shows the exchange rate, after the cheque number. */
  const rateCol = !foreign ? -1 : card ? 6 : 7;
  // Column labels: a card's debits are payments / credits, its credits charges.
  const inLabel = card ? t('card.payment') : t('bank.deposit');
  const outLabel = card ? t('card.charge') : t('bank.withdraw');

  const hasDraft = txLines.some(txFilled) || spLines.some(splitFilled) || filled(spDesc, spRef, spCheque);
  useEffect(() => {
    onDraft(account.id, hasDraft);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [account.id, hasDraft]);

  const updateTx = (id: number, patch: Partial<DraftTx>) => setTxLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  const updateSplit = (id: number, patch: Partial<SplitDraft>) => setSpLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  const tidyTx = (l: DraftTx) => setTxLines((ls) => ls.map((x) => (x.id === l.id ? tidy(x) : x)));
  const tidySplit = (l: SplitDraft) => setSpLines((ls) => ls.map((x) => (x.id === l.id ? tidy(x) : x)));
  const addTx = () => setTxLines((ls) => [...ls, mkTx()]);
  const addSplit = () => setSpLines((ls) => [...ls, mkSplit()]);

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Column order matches
   * the visual grid: date, description, deposit, withdraw, counter, tax, cheque no. A
   * value in the deposit column sets dir='in'; in the withdraw column
   * dir='out'. The grid is grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setTxLines((ls) => {
      const next = ls.slice();
      while (next.length < startRow + data.length) next.push(mkTx());
      data.forEach((vals, i) => {
        const l = { ...next[startRow + i] };
        if (vals[0]?.trim()) l.date = vals[0].trim();
        if (vals[1] !== undefined) l.desc = vals[1].trim();
        if (vals[2]?.trim()) {
          l.dir = 'in';
          l.amount = vals[2].trim();
        } else if (vals[3]?.trim()) {
          l.dir = 'out';
          l.amount = vals[3].trim();
        }
        if (vals[4] !== undefined) l.counter = vals[4].trim();
        if (vals[5] !== undefined) l.tax = vals[5].trim();
        const rest = vals.slice(6);
        if (!card && rest[0] !== undefined) l.cheque = rest.shift()!.trim();
        if (foreign && rest[0] !== undefined) l.rate = rest[0].trim();
        next[startRow + i] = tidy(l);
      });
      return next;
    });
  }

  /** Fill handle (cheque numbers count up): copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    setTxLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkTx());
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

  /** What is wrong with a line's amount or account, as an i18n text about line {n}. */
  function lineProblem(l: Money, counter: string): string {
    if (!l.amount.trim()) return t('je.err.noAmount');
    const u = parseMoney(l.amount);
    if (u === null) return t('je.err.amount');
    if (u === 0n) return t('je.err.noAmount');
    if (u < 0n && l.dir === 'out') return t('bank.err.negative').replace('{col}', outLabel);
    return counter ? '' : t('ar.err.account');
  }

  function batchProblem(): string {
    for (let i = 0; i < txLines.length; i++) {
      const l = txLines[i];
      if (!txFilled(l)) continue;
      const p = !isDate(l.date) ? t('bank.err.date')
        : lineProblem(l, l.counter)
          || (!card && l.cheque.trim() && signed(l) > 0n ? t('bank.err.chequeIn') : '')
          || (foreign && l.rate.trim() && !(Number(l.rate) > 0) ? t('bank.err.rate') : '');
      if (p) return p.replace('{n}', String(i + 1));
    }
    return txLines.some(txFilled) ? '' : t('bank.errEmpty');
  }

  function splitProblem(): string {
    if (!isDate(spDate)) return t('ar.err.date');
    for (let i = 0; i < spLines.length; i++) {
      const p = splitFilled(spLines[i]) && lineProblem(spLines[i], spLines[i].account);
      if (p) return p.replace('{n}', String(i + 1));
    }
    if (!spLines.some(splitFilled)) return t('bank.errEmpty');
    return sum(spLines) === 0n ? t('bank.err.zeroTotal') : spFx.problem;
  }

  /** Post every line that has something in it, one at a time; all are checked first. */
  async function postBatch(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    onStart();
    const p = batchProblem();
    setError(p);
    if (p) return;
    setBusy(true);
    const todo = txLines.filter(txFilled);
    const posted = new Set<number>();
    const numbers: string[] = [];
    let before = 0;
    // Only what the server said it has leaves the grid. A line whose answer
    // was lost stays, and posting it again gives the transaction it made.
    const left = (ls: DraftTx[]) => {
      const rest = ls.filter((l) => !posted.has(l.id));
      return rest.some(txFilled) ? rest : [mkTx()];
    };
    try {
      for (const l of todo) {
        const tx = await postBankTransaction(companyID, {
          account_id: account.id,
          date: l.date,
          description: l.desc,
          amount: plainUnits(signed(l)),
          counter_account: l.counter,
          tax_code: l.tax || undefined,
          cheque_no: (!card && l.cheque.trim()) || undefined,
          exchange_rate: (foreign && l.rate.trim()) || undefined,
          idempotency_key: l.key,
        });
        posted.add(l.id);
        numbers.push(tx.doc_no);
        if (tx.replayed) before++;
      }
      setTxLines(left);
      onPosted(account.id, [
        `${t('bank.post')} ✓ ${t('bank.postedCount').replace('{n}', String(numbers.length))}`,
        numbers.length > 1 ? `${numbers[0]} – ${numbers[numbers.length - 1]}` : numbers[0],
        ...(['in', 'out'] as const).filter((d) => todo.some((l) => l.dir === d))
          .map((d) => `${d === 'in' ? inLabel : outLabel} ${fmtUnits(abs(sum(todo.filter((l) => l.dir === d))))}`),
        ...(before ? [t('bank.replayed').replace('{n}', String(before))] : []),
      ].join(' · '));
    } catch (err) {
      const at = txLines.filter((l) => !posted.has(l.id)).indexOf(todo[numbers.length]) + 1;
      setTxLines(left);
      setError(t('bank.postStopped').replace('{k}', String(at)).replace('{n}', String(numbers.length))
        .replace('{why}', () => (err instanceof Error ? err.message : t('common.postFailed'))));
      onFailed(account.id);
    } finally {
      setBusy(false);
    }
  }

  /** Post a split transaction: one bank line for the signed total. */
  async function postSplit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    onStart();
    const p = splitProblem();
    setError(p);
    if (p) return;
    setBusy(true);
    try {
      const lines = spLines.filter(splitFilled);
      const tx = await postBankTransaction(companyID, {
        account_id: account.id,
        date: spDate,
        description: spDesc,
        // The total on screen: the server compares it with its own sum.
        amount: plainUnits(sum(lines)),
        reference: spRef || undefined,
        cheque_no: (!card && spCheque.trim()) || undefined,
        exchange_rate: spFx.value || undefined,
        lines: lines.map((l) => ({ account: l.account, memo: l.memo, tax_code: l.tax || undefined, amount: plainUnits(signed(l)) })),
        idempotency_key: spKey.current,
      });
      spKey.renew();
      setSpLines([mkSplit(), mkSplit()]);
      setSpDesc('');
      setSpRef('');
      setSpCheque('');
      spFx.setTyped(null);
      onPosted(account.id, [t('bank.splitPosted'), tx.doc_no, `${fmtUnits(abs(sum(lines)))} ${account.currency}`,
        ...(tx.replayed ? [t('bank.replayed').replace('{n}', '1')] : [])].join(' · '));
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
      onFailed(account.id);
    } finally {
      setBusy(false);
    }
  }

  const spTotal = sum(spLines);
  const picker = { className: 'cell', arrowOpens: false, noMatchText: t('search.noMatch') };
  const txPicker = { ...picker, options: taxOpts, emptyLabel: t('doc.noTax'), placeholder: t('doc.noTax') };
  const acctPicker = { ...picker, options: counterOptions, placeholder: t('search.typeAcct') };
  return (
    <div hidden={!shown}>
      {error && <div className="admin-msgs"><div className="error" role="alert">{error}</div></div>}
      {mode === 'split' ? (
        <form onSubmit={postSplit} onKeyDown={noEnterSubmit} onInput={() => setError('')}>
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
            onRemove={(idx) => setSpLines((ls) => (ls.length > 1 ? ls.filter((_, i) => i !== idx) : [mkSplit()]))}
            onEnterNewLine={addSplit}
            cols={[
              {
                title: t('bank.counter'), width: 240, get: (l) => l.account,
                render: (l) => <Combobox {...acctPicker} value={l.account} onChange={(v) => updateSplit(l.id, { account: v })} />,
              },
              { title: t('bank.lineMemo'), className: 'grow', get: (l) => l.memo, set: (l, v) => updateSplit(l.id, { memo: v }), kind: 'text' },
              {
                title: inLabel, className: 'num', width: 120, kind: 'amount', placeholder: '0.00', commit: tidySplit,
                get: (l) => (l.dir === 'in' ? l.amount : ''), set: (l, v) => updateSplit(l.id, { dir: 'in', amount: v }),
              },
              {
                title: outLabel, className: 'num', width: 120, kind: 'amount', placeholder: '0.00', commit: tidySplit,
                get: (l) => (l.dir === 'out' ? l.amount : ''), set: (l, v) => updateSplit(l.id, { dir: 'out', amount: v }),
              },
              {
                title: t('bank.taxCode'), width: 160, get: (l) => l.tax,
                render: (l) => <Combobox {...txPicker} value={l.tax} onChange={(v) => updateSplit(l.id, { tax: v })} />,
              },
            ]}
          />
          <div className="entry-actions">
            <button className="ghost" type="button" onClick={addSplit}>+ {t('doc.addLine')}</button>
            <span className="muted small">{card ? t('card.splitHint') : t('bank.splitHint')}</span>
            <div className="totals">
              <span className="lbl">{card
                ? (spTotal >= 0n ? t('card.splitCredit') : t('card.splitCharge'))
                : (spTotal >= 0n ? t('bank.splitIn') : t('bank.splitOut'))}</span>
              <b>{fmtUnits(abs(spTotal))} {account.currency}</b>
            </div>
            <button className="primary" type="submit" disabled={busy || !ready}>{busy ? t('ledger.posting') : t('bank.post')}</button>
          </div>
        </form>
      ) : (
        <form onSubmit={postBatch} onKeyDown={noEnterSubmit} onInput={() => setError('')} data-create={shown ? 'bank_tx' : undefined}>
          <LineGrid
            rows={txLines}
            keyOf={(l) => String(l.id)}
            onRemove={(idx) => setTxLines((ls) => (ls.length > 1 ? ls.filter((_, i) => i !== idx) : [mkTx()]))}
            onEnterNewLine={addTx}
            onPasteGrid={pasteGrid}
            onFillDown={fillDown}
            cols={[
              { title: t('bank.date'), width: 130, get: (l) => l.date, set: (l, v) => updateTx(l.id, { date: v }), kind: 'date' },
              { title: t('bank.desc'), className: 'grow', get: (l) => l.desc, set: (l, v) => updateTx(l.id, { desc: v }), kind: 'text' },
              {
                title: inLabel, className: 'num', width: 120, kind: 'amount', placeholder: '0.00', commit: tidyTx,
                get: (l) => (l.dir === 'in' ? l.amount : ''), set: (l, v) => updateTx(l.id, { dir: 'in', amount: v }),
              },
              {
                title: outLabel, className: 'num', width: 120, kind: 'amount', placeholder: '0.00', commit: tidyTx,
                get: (l) => (l.dir === 'out' ? l.amount : ''), set: (l, v) => updateTx(l.id, { dir: 'out', amount: v }),
              },
              {
                title: t('bank.counter'), width: card ? 220 : 190, get: (l) => l.counter,
                render: (l) => <Combobox {...acctPicker} value={l.counter} onChange={(v) => updateTx(l.id, { counter: v })} />,
              },
              {
                title: t('bank.taxCode'), width: card ? 160 : 130, get: (l) => l.tax,
                render: (l) => <Combobox {...txPicker} value={l.tax} onChange={(v) => updateTx(l.id, { tax: v })} />,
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
              <b>{fmtUnits(sum(txLines.filter((l) => l.dir === 'in')))}</b>
              <span className="lbl">{outLabel}</span>
              <b>{fmtUnits(-sum(txLines.filter((l) => l.dir === 'out')))}</b>
            </div>
            <button className="primary" type="submit" disabled={busy || !ready}>{busy ? t('ledger.posting') : t('bank.post')}</button>
          </div>
        </form>
      )}
    </div>
  );
}

const abs = (u: bigint) => (u < 0n ? -u : u);
