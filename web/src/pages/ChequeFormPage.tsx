import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { listBankAccounts, listParties, listTaxCodes, type TaxCode } from '../lib/api';
import { amountInWords } from '../lib/amountInWords';
import { getCheque, nextCheque, useChequeBooks, writeCheque, type WrittenCheque } from '../lib/cheques';
import { newPath, openDocs, type DocRow } from '../lib/docs';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { decimals, isNumber } from '../lib/calc';
import { useCompanyCurrencies } from '../lib/currencies';
import { todayStr } from '../lib/fiscalYear';
import { allReady, useNeeded } from '../lib/needed';
import { useLang } from '../lib/i18n';
import { useIdemKey } from '../lib/idempotency';
import { useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { usePageTitle } from '../lib/pageTitle';
import { taxOptions } from '../lib/partyLabel';
import type { BankAccount, Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import Combobox from '../components/Combobox';
import { lastBankKey } from '../components/CreateMenu';
import DocTax, { badTax, type TaxOverrides } from '../components/DocTax';
import { RateField, useExchangeRate } from '../components/ExchangeRate';
import LineGrid from '../components/LineGrid';
import LoadProblem from '../components/LoadProblem';
import { Combobox as PayeeBox, DatePicker, MessageBar, Select, toast } from '../ui';
import { getItem } from '../lib/storage';

interface DraftLine {
  id: number;
  account: string;
  description: string;
  tax: string;
  amount: string;
}
/** The grid's columns in the order they are pasted. */
const FIELDS = ['account', 'description', 'tax', 'amount'] as const;

let nextId = 1;
const mkLine = (tax = ''): DraftLine => ({ id: nextId++, account: '', description: '', tax, amount: '' });
const isBlank = (l: DraftLine) => !l.amount.trim() && !l.description.trim();
const sameName = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Write a cheque (?copy=<id> starts from another, ?account=<gl code> picks the account). */
export default function ChequeFormPage() {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();
  const copy = params.get('copy') ?? '';
  const [round, setRound] = useState(0);
  const [from, setFrom] = useState<WrittenCheque | null>(null);
  const banks = useNeeded(async () => (await listBankAccounts(companyID)).filter((a) => a.kind !== 'credit_card'), [] as BankAccount[], [companyID, round]);
  const { data: accounts } = banks;
  const [error, setError] = useState('');
  const { company } = useCompany(companyID);
  usePageTitle(t('chq.write'), company?.Name);

  useEffect(() => {
    let live = true;
    const fail = (e: unknown) => live && setError(e instanceof Error ? e.message : t('common.loadFailed'));
    setFrom(null);
    setError('');
    if (copy) getCheque(companyID, copy).then((c) => live && setFrom(c)).catch(fail);
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, copy, round]);

  const ready = banks.ready && (!copy || round > 0 || from !== null);
  return (
    <div className="page">
      <main className="content je-page ar-form chq-write">
        <header className="page-head">
          <Link className="ghost back-link" to={`/c/${companyID}/cheques`}><ArrowLeft size={14} /> {t('nav.cheques')}</Link>
          <h1>{t('chq.write')}</h1>
        </header>
        <LoadProblem of={[banks]} />
        {error && <div className="error" role="alert">{error}</div>}
        {!ready && !error && !banks.error && <p className="muted">{t('common.loading')}</p>}
        {ready && accounts.length === 0 && (
          <section className="card"><p className="muted">{t('cheque.noAccount')} <Link to={`/c/${companyID}/bank?new=bank_account`}>{t('nav.bankAccounts')}</Link></p></section>
        )}
        {ready && accounts.length > 0 && (
          <Form key={`${copy}|${round}`} companyID={companyID} accounts={accounts} from={round === 0 ? from : null}
            wanted={params.get('account') ?? ''} onAnother={() => setRound((n) => n + 1)} />
        )}
      </main>
    </div>
  );
}

function Form({ companyID, accounts, from, wanted, onAnother }: {
  companyID: string;
  accounts: BankAccount[];
  from: WrittenCheque | null;
  wanted: string;
  onAnother: () => void;
}) {
  const { t } = useLang();
  const navigate = useNavigate();
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const { books, reload: reloadBooks } = useChequeBooks(companyID);
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);
  const people = useNeeded(async () => (await listParties(companyID)) ?? [], [] as Party[], [companyID]);
  const { data: parties } = people;
  const needs = [chart, cur, taxes, people];
  const ready = allReady(needs);
  const [open, setOpen] = useState<DocRow[]>([]);

  const [accountID, setAccountID] = useState(() => {
    const last = getItem(lastBankKey(companyID));
    const first = accounts.find((a) => a.gl_code === wanted) ?? accounts.find((a) => a.id === from?.account_id)
      ?? accounts.find((a) => a.id === last) ?? accounts[0];
    return first.id;
  });
  const [payee, setPayee] = useState(from?.payee ?? '');
  /** null: the account's next number. */
  const [numberTyped, setNumber] = useState<string | null>(null);
  const [date, setDate] = useState(todayStr);
  const [memo, setMemo] = useState(from?.memo ?? '');
  const [included, setIncluded] = useState(from?.tax_included ?? false);
  const [lines, setLines] = useState<DraftLine[]>(() => (from
    ? from.lines.map((l) => ({ id: nextId++, account: l.account_code, description: l.description, tax: l.tax_code, amount: plainUnits(toUnits(l.amount)) }))
    : [mkLine(), mkLine()]));
  /** The vendor's tax amounts, where they differ from the computed. */
  const [overrides, setOverrides] = useState<TaxOverrides>({});
  const [gross, setGross] = useState('0');
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const idemKey = useIdemKey('cheque');
  const release = useLeaveGuard(touched);

  const account = accounts.find((a) => a.id === accountID) ?? accounts[0];
  const currency = account.currency;
  const fx = useExchangeRate(companyID, currency, cur.base, date);
  const number = numberTyped ?? nextCheque(books, account.gl_code);
  /** Names are unique among customers and vendors, so the name says who it is. */
  const party = parties.find((p) => sameName(p.name, payee));
  const payeeOpts = useMemo(() => parties.map((p) => ({
    value: p.name, label: p.name, keywords: [p.email, p.phone].filter(Boolean).join(' '),
    hint: t(p.type === 'customer' ? 'party.customer' : 'party.vendor'),
  })), [parties, t]);
  const taxOpts = useMemo(() => taxOptions(taxes.data), [taxes.data]);
  const accountOpts = useMemo(() => postableOptions(chart.accounts, { currency, base: cur.base, bank: false }), [chart.accounts, currency, cur.base]);
  const taxLines = useMemo(() => lines.map((l) => ({ amount: l.amount.replace(/,/g, ''), tax_code: l.tax })), [lines]);
  // A corrected tax amount belongs to the lines it was read against.
  const taxKey = JSON.stringify([included, taxLines.filter((l) => l.tax_code && toUnits(l.amount) !== 0n)]);
  const taxKeyRead = useRef(taxKey);
  useEffect(() => {
    if (taxKeyRead.current === taxKey) return;
    taxKeyRead.current = taxKey;
    setOverrides({});
  }, [taxKey]);

  // A bill that is already entered is paid with "Pay bills", not again here.
  // Only a reminder: without an answer there is none.
  const vendorID = party && party.type !== 'customer' ? party.id : '';
  useEffect(() => {
    setOpen([]);
    if (!vendorID) return;
    let live = true;
    openDocs(companyID, 'ap', vendorID).then((x) => live && setOpen(x)).catch(() => {});
    return () => {
      live = false;
    };
  }, [companyID, vendorID]);
  const owed = [...new Set(open.map((d) => d.currency))]
    .map((c) => `${fmtUnits(open.filter((d) => d.currency === c).reduce((s, d) => s + toUnits(d.left), 0n))} ${c}`).join(' + ');

  function change(fn: (ls: DraftLine[]) => DraftLine[]) {
    setTouched(true);
    setLines(fn);
  }
  const update = (id: number, p: Partial<DraftLine>) => change((ls) => ls.map((l) => (l.id === id ? { ...l, ...p } : l)));
  const newLine = () => mkLine(party?.default_tax_code ?? '');
  const addLine = () => change((ls) => [...ls, newLine()]);

  /** Pick or type the payee; untaxed lines take its default tax code. */
  function pickPayee(name: string) {
    setTouched(true);
    setPayee(name);
    const tax = parties.find((p) => sameName(p.name, name))?.default_tax_code;
    if (tax) setLines((ls) => ls.map((l) => (l.tax ? l : { ...l, tax })));
  }

  /** Paste a clipboard grid from `startRow`; columns as FIELDS. */
  function pasteGrid(startRow: number, data: string[][]) {
    change((ls) => {
      const next = ls.slice();
      while (next.length < startRow + data.length) next.push(newLine());
      data.forEach((vals, i) => {
        const l = { ...next[startRow + i] };
        FIELDS.forEach((f, c) => {
          const v = vals[c]?.trim();
          if (v !== undefined) l[f] = v;
        });
        next[startRow + i] = l;
      });
      return next;
    });
  }

  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    const f = FIELDS[col];
    if (!f) return;
    change((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(newLine());
      for (let i = startRow + 1; i <= endRow; i++) next[i] = { ...next[i], [f]: value };
      return next;
    });
  }

  function problem(): string {
    if (!ready) return t('load.wait');
    if (!payee.trim()) return t('chq.err.payee');
    if (!number.trim()) return t('chq.err.number');
    if (!date) return t('ar.err.date');
    for (let i = 0; i < lines.length; i++) {
      const l = lines[i];
      if (isBlank(l)) continue;
      const n = String(i + 1);
      if (!l.account) return t('ar.err.account').replace('{n}', n);
      if (!isNumber(l.amount) || decimals(l.amount) > 2) return t('chq.err.amount').replace('{n}', n);
    }
    if (lines.every(isBlank)) return t('ar.err.lines');
    const tax = badTax(overrides);
    if (tax) return t('doc.err.tax').replace('{code}', tax);
    return toUnits(gross) > 0n ? fx.problem : t('chq.err.total');
  }

  async function post(another: boolean) {
    if (busy) return;
    const p = problem();
    setError(p);
    if (p) return;
    setBusy(true);
    try {
      const c = await writeCheque(companyID, {
        account_id: account.id,
        date,
        payee_id: party?.id ?? '',
        payee: payee.trim(),
        cheque_no: number.trim(),
        memo: memo.trim(),
        tax_included: included,
        exchange_rate: fx.value || undefined,
        lines: lines.filter((l) => !isBlank(l)).map((l) => ({
          account_code: l.account, description: l.description.trim(), amount: l.amount.replace(/,/g, '').trim(), tax_code: l.tax,
        })),
        tax_overrides: Object.entries(overrides).map(([code, amount]) => ({ code, amount })),
        idempotency_key: idemKey.current,
      });
      release();
      toast.success(t('chq.posted').replace('{no}', c.number).replace('{amt}', `${fmtUnits(toUnits(c.total))} ${currency}`));
      if (another) onAnother();
      else navigate(`/c/${companyID}/cheques/${c.id}`, { replace: true });
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
      reloadBooks();
      setBusy(false);
    }
  }

  // Ctrl+Enter posts, Ctrl+Shift+Enter posts and starts another. Leave the
  // cell first, so what was typed in it counts.
  const postRef = useRef(post);
  postRef.current = post;
  function onKey(e: KeyboardEvent) {
    if (e.key !== 'Enter' || !(e.ctrlKey || e.metaKey)) return;
    e.preventDefault();
    e.stopPropagation();
    (document.activeElement as HTMLElement | null)?.blur();
    const another = e.shiftKey;
    setTimeout(() => postRef.current(another), 0);
  }

  const picker = { className: 'cell', arrowOpens: false, noMatchText: t('search.noMatch') };
  return (
    <section className="card entry-card" data-create="cheque" onKeyDownCapture={onKey} onInput={() => setError('')}>
      <div className="entry-head ar-head">
        <div className="fld grow">
          <span>{t('chq.payee')}</span>
          <PayeeBox value={payee} onChange={pickPayee} options={payeeOpts} freeText keepTyped placeholder={t('chq.payeePh')} ariaLabel={t('chq.payee')} />
          {payee.trim() && !party && parties.length > 0 && <small className="muted">{t('chq.oneOff')}</small>}
        </div>
        <div className="fld chq-account">
          <span>{t('cheque.account')}</span>
          <Select value={accountID} onChange={(v) => { setAccountID(v); setNumber(null); setTouched(true); }} ariaLabel={t('cheque.account')}
            options={accounts.map((a) => ({ value: a.id, label: `${a.gl_code} · ${a.name}${a.currency !== cur.base ? ` (${a.currency})` : ''}` }))} />
          <small className={toUnits(gross) > toUnits(account.balance) ? 'ar-late' : 'muted'}>{t('bank.balance')} {fmtUnits(toUnits(account.balance))} {currency}</small>
        </div>
        <div className="fld ar-f">
          <span>{t('cheque.number')}</span>
          <input value={number} onChange={(e) => { setNumber(e.target.value); setTouched(true); }} aria-label={t('cheque.number')} inputMode="numeric" autoComplete="off" {...NO_AUTOFILL} />
        </div>
        <div className="fld ar-f">
          <span>{t('doc.date')}</span>
          <DatePicker value={date} onChange={(v) => { setDate(v); setTouched(true); }} ariaLabel={t('doc.date')} />
        </div>
      </div>
      <div className="entry-head ar-head">
        <div className="fld grow">
          <span>{t('ar.memo')}</span>
          <input value={memo} onChange={(e) => { setMemo(e.target.value); setTouched(true); }} aria-label={t('ar.memo')} autoComplete="off" />
        </div>
        <div className="fld ar-f">
          <span>{t('chq.amounts')}</span>
          <Select value={included ? 'in' : 'ex'} onChange={(v) => { setIncluded(v === 'in'); setTouched(true); }} ariaLabel={t('chq.amounts')}
            options={[{ value: 'ex', label: t('chq.beforeTax') }, { value: 'in', label: t('chq.withTax') }]} />
        </div>
        <RateField fx={fx} onTouched={() => setTouched(true)} />
      </div>
      {open.length > 0 && (
        <MessageBar tone="warning">
          {t('chq.openBills').replace('{who}', party?.name ?? '').replace('{n}', String(open.length)).replace('{amt}', owed)}{' '}
          <Link to={`${newPath(companyID, 'ap', 'payments')}&doc=${open[0].id}`}>{t('chq.payBills')}</Link>
        </MessageBar>
      )}

      <div className="je-grid">
        <LineGrid
          rows={lines}
          keyOf={(l) => String(l.id)}
          onRemove={(idx) => change((ls) => (ls.length > 1 ? ls.filter((_, i) => i !== idx) : [newLine()]))}
          onEnterNewLine={addLine}
          onPasteGrid={pasteGrid}
          pasteInPickers
          onFillDown={fillDown}
          cols={[
            {
              title: t('ledger.account'), width: 280, get: (l) => l.account,
              render: (l) => (
                <Combobox {...picker} value={l.account} onChange={(v) => (v === l.account ? undefined : update(l.id, { account: v }))}
                  options={accountOpts} placeholder={t('search.typeAcct')} ariaLabel={t('ledger.account')} />
              ),
            },
            { title: t('ar.desc'), className: 'grow', get: (l) => l.description, set: (l, v) => update(l.id, { description: v }), kind: 'text' },
            {
              title: t('doc.tax'), width: 170, get: (l) => l.tax,
              render: (l) => (
                <Combobox {...picker} value={l.tax} onChange={(v) => (v === l.tax ? undefined : update(l.id, { tax: v }))}
                  options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} ariaLabel={t('doc.tax')} />
              ),
            },
            { title: t(included ? 'chq.amountIn' : 'doc.amount'), className: 'num', width: 140, get: (l) => l.amount, set: (l, v) => update(l.id, { amount: v }), kind: 'amount', placeholder: '0.00' },
          ]}
        />
      </div>

      <div className="ar-under">
        <div>
          <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
          <span className="muted small">{t('common.pasteHint')}</span>
        </div>
        <DocTax companyID={companyID} date={date} currency={currency} lines={taxLines} onTotal={setGross} full inclusive={included}
          overrides={overrides} onOverrides={(o) => { setOverrides(o); setTouched(true); }} />
      </div>
      {toUnits(gross) > 0n && <p className="chq-words" lang="en">{amountInWords(gross)}</p>}

      <LoadProblem of={needs} />
      {error && <div className="error" role="alert">{error}</div>}
      <div className="entry-actions ar-actions">
        <Link className="ghost" to={`/c/${companyID}/cheques`}>{t('common.cancel')}</Link>
        <div className="totals">
          <span className="lbl">{t('doc.grandTotal')}</span>
          <b>{fmtUnits(toUnits(gross))} {currency}</b>
          {fx.foreign && <span className="muted small">≈ {fx.inBase(toUnits(gross)) || '—'}</span>}
        </div>
        <button onClick={() => post(true)} disabled={busy || !ready} title="Ctrl+Shift+Enter">{t('je.postNew')}</button>
        <button className="primary" onClick={() => post(false)} disabled={busy || !ready} title="Ctrl+Enter">{t(busy ? 'ledger.posting' : 'ledger.post')}</button>
      </div>
    </section>
  );
}
