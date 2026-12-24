import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { listParties, listTaxCodes, type TaxCode } from '../lib/api';
import { COLL, CREATE, getDoc, pageDocs, postDoc, useDocText, type Doc, type Mod } from '../lib/docs';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { useCompanyCurrencies } from '../lib/currencies';
import { addMonths, todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { usePageTitle } from '../lib/pageTitle';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import { addDays } from '../lib/reportPeriods';
import type { Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import Combobox from '../components/Combobox';
import { DocNumberField } from '../components/DocNumberField';
import DocTax, { lineAmount, type TaxOverrides } from '../components/DocTax';
import { RateField, useExchangeRate } from '../components/ExchangeRate';
import LineGrid from '../components/LineGrid';
import { Combobox as PartyBox, confirm, DatePicker, Select, toast } from '../ui';

type Kind = 'docs' | 'credits';

interface DraftLine {
  id: number;
  account: string;
  description: string;
  qty: string;
  unit_price: string;
  tax: string;
}
/** The grid's columns in the order they are pasted. */
const FIELDS = ['account', 'description', 'qty', 'unit_price', 'tax'] as const;

let nextId = 1;
/** The account a new line starts with: sales, or general expenses. */
const DEFAULT_ACCOUNT: Record<Mod, string> = { ar: '4000', ap: '6000' };
const mkLine = (mod: Mod, tax = ''): DraftLine => ({ id: nextId++, account: DEFAULT_ACCOUNT[mod], description: '', qty: '1', unit_price: '', tax });
const isBlank = (l: DraftLine) => !l.unit_price.trim() && !l.description.trim();
const isNumber = (s: string) => /^-?(\d[\d,]*\.?\d*|\.\d+)$/.test(s.trim());
/** "2.5000" → "2.5": what the server stores, without the padding. */
const trim0 = (s: string) => (s.includes('.') ? s.replace(/\.?0+$/, '') : s);

/** New invoice or bill (?copy=<id>), or new credit (?from=<id> credits that document). */
export default function DocFormPage({ mod, kind }: { mod: Mod; kind: Kind }) {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const source = params.get(kind === 'credits' ? 'from' : 'copy') ?? '';
  const [round, setRound] = useState(0);
  const [doc, setDoc] = useState<Doc | null>(null);
  const [error, setError] = useState('');
  const { company } = useCompany(companyID);
  usePageTitle(m(`new.${kind}`), company?.Name);

  // The invoice to copy or to credit.
  useEffect(() => {
    setDoc(null);
    setError('');
    if (!source) return;
    let live = true;
    getDoc(companyID, mod, 'docs', source)
      .then((d) => live && setDoc(d))
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, source]);

  const list = `/c/${companyID}/${mod}${kind === 'credits' ? '?tab=credits' : ''}`;
  const from = source && round === 0 ? doc : null;
  return (
    <div className="page">
      <main className="content je-page ar-form">
        <header className="page-head">
          <Link className="ghost back-link" to={list}><ArrowLeft size={14} /> {m('back')}</Link>
          <h1>{m(`new.${kind}`)}</h1>
        </header>
        {error && <div className="error" role="alert">{error}</div>}
        {source && round === 0 && !doc
          ? !error && <p className="muted">{t('common.loading')}</p>
          : <Form key={`${kind}|${source}|${round}`} mod={mod} kind={kind} companyID={companyID} from={from} list={list} onAnother={() => setRound((n) => n + 1)} />}
      </main>
    </div>
  );
}

function Form({ mod, kind, companyID, from, list, onAnother }: {
  mod: Mod;
  kind: Kind;
  companyID: string;
  from: Doc | null;
  list: string;
  onAnother: () => void;
}) {
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const credit = kind === 'credits';
  /** Crediting a document: its party and currency are fixed. */
  const against = credit ? from : null;
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const [customers, setCustomers] = useState<Party[]>([]);

  const [number, setNumber] = useState({ no: '', goOn: false });
  const [contact, setContact] = useState(from?.party_id ?? '');
  const [date, setDate] = useState(todayStr);
  /** null: follows the date and the party's terms. */
  const [duePick, setDue] = useState<string | null>(null);
  const [currencyPick, setCurrency] = useState(from?.currency ?? '');
  const [reference, setReference] = useState(against && mod === 'ar' ? against.no : '');
  const [memo, setMemo] = useState(against ? '' : from?.memo ?? '');
  const [lines, setLines] = useState<DraftLine[]>(() => (from?.lines?.length
    ? from.lines.map((l) => ({
      id: nextId++, account: l.account_code, description: l.description, qty: trim0(l.qty),
      unit_price: /\.\d\d0*$/.test(l.unit_price) ? plainUnits(toUnits(l.unit_price)) : trim0(l.unit_price), tax: l.tax_code_id,
    }))
    : [mkLine(mod), mkLine(mod), mkLine(mod)]));
  /** Bills: the vendor's tax amounts, where they differ from the computed. */
  const [overrides, setOverrides] = useState<TaxOverrides>(() => (against && mod === 'ap'
    ? Object.fromEntries((against.tax_breakdown ?? []).map((x) => [x.code, plainUnits(toUnits(x.amount))]))
    : {}));
  const [gross, setGross] = useState('0');
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // One key per form: a retry after a lost response posts nothing twice.
  const idemKey = useRef(`web:${mod}:${Date.now()}:${Math.random().toString(36).slice(2, 10)}`);
  const release = useLeaveGuard(touched && !busy);

  useEffect(() => {
    let live = true;
    const fail = (e: unknown) => live && setError(e instanceof Error ? e.message : t('common.loadFailed'));
    listTaxCodes(companyID).then((x) => live && setTaxCodes(x ?? [])).catch(fail);
    listParties(companyID, mod === 'ar' ? 'customer' : 'vendor').then((x) => live && setCustomers(x ?? [])).catch(fail);
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, kind]);

  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  const customerOpts = useMemo(() => partyOptions(customers, t('party.bothMark')), [customers, t]);
  const customer = customers.find((p) => p.id === contact);
  const currency = currencyPick || (customer && cur.codes.includes(customer.currency) ? customer.currency : '') || cur.base;
  const fx = useExchangeRate(companyID, currency, cur.base, date);
  const accountOpts = useMemo(() => postableOptions(chart.accounts, mod === 'ar'
    ? { types: ['income', 'expense'], bank: false }
    : { types: ['expense', 'asset'], currency, base: cur.base, bank: false }), [chart.accounts, mod, currency, cur.base]);
  const due = duePick ?? (customer?.payment_terms_days != null ? addDays(date, customer.payment_terms_days) : addMonths(date, 1));
  const taxLines = useMemo(() => lines.map((l) => ({ amount: lineAmount(l.qty, l.unit_price), tax_code: l.tax })), [lines]);
  // A corrected tax amount belongs to the lines it was read against.
  const taxKey = JSON.stringify(taxLines.filter((l) => l.tax_code && toUnits(l.amount) !== 0n));
  const taxKeyRead = useRef(taxKey);
  useEffect(() => {
    if (taxKeyRead.current === taxKey) return;
    taxKeyRead.current = taxKey;
    setOverrides({});
  }, [taxKey]);

  function change(fn: (ls: DraftLine[]) => DraftLine[]) {
    setTouched(true);
    setLines(fn);
  }
  const update = (id: number, p: Partial<DraftLine>) => change((ls) => ls.map((l) => (l.id === id ? { ...l, ...p } : l)));
  const newLine = () => mkLine(mod, customer?.default_tax_code ?? '');
  const addLine = () => change((ls) => [...ls, newLine()]);

  /** Pick the customer; untaxed lines take its default tax code. */
  function pickCustomer(id: string) {
    setTouched(true);
    setContact(id);
    const tax = customers.find((p) => p.id === id)?.default_tax_code;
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
          if (v === undefined) return;
          if (f === 'account') l.account = v || l.account;
          else if (f === 'qty') l.qty = v || '1';
          else l[f] = v;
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
    if (!date) return m('err.date');
    if (!credit && due && due < date) return m('err.due');
    let any = false;
    for (let i = 0; i < lines.length; i++) {
      const l = lines[i];
      if (isBlank(l)) continue;
      any = true;
      const n = String(i + 1);
      if (!l.account) return m('err.account').replace('{n}', n);
      if (l.qty.trim() && !isNumber(l.qty)) return m('err.qty').replace('{n}', n);
      if (!isNumber(l.unit_price)) return m('err.price').replace('{n}', n);
    }
    return any ? fx.problem : m('err.lines');
  }

  /** A bill's number is ours, so entering one vendor invoice twice is caught by the vendor's number. */
  async function enteredBefore(): Promise<string> {
    const ref = reference.trim().toLowerCase();
    if (mod !== 'ap' || !contact || !ref) return '';
    const page = await pageDocs(companyID, mod, kind, { limit: 100, party: contact, q: reference.trim() });
    return page.items.find((d) => d.status !== 'void' && [d.reference, d.no].some((x) => x.trim().toLowerCase() === ref))?.no ?? '';
  }

  async function post(another: boolean) {
    if (busy) return;
    const p = problem();
    setError(p);
    if (p) return;
    setBusy(true);
    try {
      const twice = await enteredBefore();
      if (twice && !(await confirm({
        title: m('twice').replace('{ref}', reference.trim()), body: m('twiceBody').replace('{no}', twice), confirmLabel: m('twiceGo'),
      }))) {
        setBusy(false);
        return;
      }
      // An untouched number is left to the server, so two people entering
      // documents at once each get their own.
      const res = await postDoc(companyID, mod, kind, {
        no: number.no.trim(),
        goOn: number.goOn,
        party_id: contact,
        currency,
        exchange_rate: fx.value,
        date,
        due_date: credit ? undefined : due,
        source_id: against?.id,
        reference: reference.trim(),
        memo: memo.trim(),
        idempotency_key: idemKey.current,
        lines: lines.filter((l) => !isBlank(l)).map((l) => ({
          account_code: l.account,
          description: l.description.trim(),
          qty: l.qty.replace(/,/g, '').trim() || '1',
          unit_price: l.unit_price.replace(/,/g, '').trim(),
          tax_code_id: l.tax || undefined,
        })),
        tax_overrides: Object.entries(overrides).map(([code, amount]) => ({ code, amount })),
      });
      release();
      toast.success(m(`posted.${kind}`).replace('{no}', res.no)
        .replace('{amt}', `${fmtUnits(toUnits(res.total))} ${currency}`));
      if (another) onAnother();
      else navigate(`/c/${companyID}/${mod}/${COLL[mod][kind]}/${res.id}`, { replace: true });
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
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
    const another = e.shiftKey && !against;
    setTimeout(() => postRef.current(another), 0);
  }

  const picker = { className: 'cell', arrowOpens: false, noMatchText: t('search.noMatch') };
  return (
    <section className="card entry-card" data-create={CREATE[mod][kind]} onKeyDownCapture={onKey} onInput={() => setError('')}>
      {against && <p className="je-correct ar-note">{m('creditFor').replace('{no}', against.no)}</p>}
      <div className="entry-head ar-head">
        <div className="fld grow">
          <span>{t(mod === 'ar' ? 'party.customer' : 'party.vendor')}</span>
          <PartyBox value={contact} onChange={pickCustomer} options={customerOpts} emptyLabel={m('noParty')}
            placeholder={t('search.typeParty')} ariaLabel={t(mod === 'ar' ? 'party.customer' : 'party.vendor')} disabled={!!against} />
        </div>
        <DocNumberField companyID={companyID} mod={mod} kind={kind} date={date} value={number}
          onChange={(v) => { setNumber(v); setTouched(true); }} />
        <div className="fld ar-f">
          <span>{t('doc.date')}</span>
          <DatePicker value={date} onChange={setDate} ariaLabel={t('doc.date')} />
        </div>
        {!credit && (
          <div className="fld ar-f">
            <span>{t('doc.due')}</span>
            <DatePicker value={due} onChange={setDue} ariaLabel={t('doc.due')} />
          </div>
        )}
        <div className="fld ar-cur">
          <span>{t('ledger.currency')}</span>
          <Select value={currency} onChange={setCurrency} ariaLabel={t('ledger.currency')} disabled={!!against || cur.codes.length <= 1}
            options={(cur.codes.includes(currency) ? cur.codes : [currency, ...cur.codes]).map((c) => ({ value: c, label: c }))} />
        </div>
      </div>
      <div className="entry-head ar-head">
        <div className="fld ar-ref">
          <span>{m(credit ? 'creditRef' : 'reference')}</span>
          <input value={reference} onChange={(e) => { setReference(e.target.value); setTouched(true); }} aria-label={m(credit ? 'creditRef' : 'reference')} autoComplete="off" {...NO_AUTOFILL} />
        </div>
        <div className="fld grow">
          <span>{m('memo')}</span>
          <input value={memo} onChange={(e) => { setMemo(e.target.value); setTouched(true); }} aria-label={m('memo')} autoComplete="off" />
        </div>
        <RateField fx={fx} onTouched={() => setTouched(true)} />
      </div>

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
              title: m('lineAcct'), width: 240, get: (l) => l.account,
              render: (l) => (
                <Combobox {...picker} value={l.account} onChange={(v) => (v === l.account ? undefined : update(l.id, { account: v }))}
                  options={accountOpts} placeholder={t('search.typeAcct')} ariaLabel={m('lineAcct')} />
              ),
            },
            { title: m('desc'), className: 'grow', get: (l) => l.description, set: (l, v) => update(l.id, { description: v }), kind: 'text' },
            { title: t('doc.qty'), className: 'num', width: 80, get: (l) => l.qty, set: (l, v) => update(l.id, { qty: v }), kind: 'int', placeholder: '1' },
            { title: t('doc.price'), className: 'num', width: 120, get: (l) => l.unit_price, set: (l, v) => update(l.id, { unit_price: v }), kind: 'amount', placeholder: '0.00' },
            {
              title: t('doc.tax'), width: 170, get: (l) => l.tax,
              render: (l) => (
                <Combobox {...picker} value={l.tax} onChange={(v) => (v === l.tax ? undefined : update(l.id, { tax: v }))}
                  options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} ariaLabel={t('doc.tax')} />
              ),
            },
            { title: t('doc.amount'), className: 'num', width: 120, get: (l) => (isBlank(l) ? '' : fmtUnits(toUnits(lineAmount(l.qty, l.unit_price)))) },
          ]}
        />
      </div>

      <div className="ar-under">
        <div>
          <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
          <span className="muted small">{t('common.pasteHint')}</span>
        </div>
        <DocTax companyID={companyID} date={date} currency={currency} lines={taxLines} onTotal={setGross} full
          overrides={mod === 'ap' ? overrides : undefined} onOverrides={mod === 'ap' ? setOverrides : undefined} />
      </div>

      {error && <div className="error" role="alert">{error}</div>}
      <div className="entry-actions ar-actions">
        <Link className="ghost" to={against ? `/c/${companyID}/${mod}/${COLL[mod].docs}/${against.id}` : list}>{t('common.cancel')}</Link>
        <div className="totals">
          <span className="lbl">{t('doc.grandTotal')}</span>
          <b>{fmtUnits(toUnits(gross))} {currency}</b>
          {fx.foreign && <span className="muted small">≈ {fx.inBase(toUnits(gross)) || '—'}</span>}
        </div>
        {!against && <button onClick={() => post(true)} disabled={busy} title="Ctrl+Shift+Enter">{t('je.postNew')}</button>}
        <button className="primary" onClick={() => post(false)} disabled={busy} title="Ctrl+Enter">{t(busy ? 'ledger.posting' : 'ledger.post')}</button>
      </div>
    </section>
  );
}
