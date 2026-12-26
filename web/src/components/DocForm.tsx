import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Plus } from 'lucide-react';
import { createParty, listParties, listTaxCodes, type TaxCode } from '../lib/api';
import { decimals, isNumber } from '../lib/calc';
import { COLL, CREATE, pageDocs, postDoc, useDocText, type Doc, type DocRequest, type Mod } from '../lib/docs';
import { postableAccounts, postableOptions, useChartAccounts } from '../lib/accounts';
import { useCompanyCurrencies } from '../lib/currencies';
import { addMonths, todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { useIdemKey } from '../lib/idempotency';
import { useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { hasBadDate } from '../lib/validity';
import { allReady, useNeeded } from '../lib/needed';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { partySummary } from '../lib/parties';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import { addDays } from '../lib/reportPeriods';
import type { Party, PartyInput } from '../lib/types';
import { useRefreshOnFocus } from '../lib/refresh';
import { DocNumberField } from './DocNumberField';
import DocTax, { badTax, lineAmount, type TaxOverrides } from './DocTax';
import { RateField, useExchangeRate } from './ExchangeRate';
import LineGrid from './LineGrid';
import LoadProblem from './LoadProblem';
import { Badge, Combobox, confirm, DatePicker, Select, toast } from '../ui';
import ActionError from './ActionError';

export type DocFormKind = 'docs' | 'credits';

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
const mkLine = (mod: Mod, tax = '', account = DEFAULT_ACCOUNT[mod]): DraftLine => ({ id: nextId++, account, description: '', qty: '1', unit_price: '', tax });
const isBlank = (l: DraftLine) => !l.unit_price.trim() && !l.description.trim();
/** "2.5000" → "2.5": what the server stores, without the padding. */
const trim0 = (s: string) => (s.includes('.') ? s.replace(/\.?0+$/, '') : s);
const price = (s: string) => (/\.\d\d0*$/.test(s) ? plainUnits(toUnits(s)) : trim0(s));

/** What a form starts with when it was read from a file (IntakeBillPage). */
export interface DocStart extends DocRequest {
  /** The total printed on the file; the form shows how far it is off. */
  printed: string;
  /** The vendor as printed, to add when it is not on the list. */
  newParty: PartyInput | null;
}

/**
 * The form of an invoice, a bill or a credit: blank, a copy of or a credit
 * against `from`, or filled in from a file (`start`, whose page posts it).
 */
export default function DocForm({ mod, kind, companyID, from, start, party = '', list, onAnother, onPost }: {
  mod: Mod;
  kind: DocFormKind;
  companyID: string;
  from?: Doc | null;
  start?: DocStart;
  /** The customer or vendor a blank form starts with. */
  party?: string;
  /** Where Cancel leads. */
  list: string;
  /** Posting and starting another; without it there is no such button. */
  onAnother?: () => void;
  /** Posts instead of the form; false: not posted after all. */
  onPost?: (d: DocRequest) => Promise<boolean>;
}) {
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const credit = kind === 'credits';
  /** Crediting a document: its party and currency are fixed. */
  const against = credit && from ? from : null;
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);
  const people = useNeeded(async () => (await listParties(companyID, mod === 'ar' ? 'customer' : 'vendor')) ?? [], [] as Party[], [companyID, mod]);
  const { data: customers } = people;
  const needs = [chart, cur, taxes, people];
  const ready = allReady(needs);

  // Back after a while: accounts, taxes and contacts added elsewhere can be picked.
  useRefreshOnFocus(() => needs.forEach((n) => n.reload()));

  const [number, setNumber] = useState({ no: '', goOn: false });
  const [contact, setContact] = useState(start?.party_id ?? from?.party_id ?? '');
  const [date, setDate] = useState(() => start?.date || todayStr());
  /** null: follows the date and the party's terms. */
  const [duePick, setDue] = useState<string | null>(start?.due_date || null);
  const [currencyPick, setCurrency] = useState(start?.currency ?? from?.currency ?? '');
  const [reference, setReference] = useState(start?.reference ?? (against && mod === 'ar' ? against.no : ''));
  const [memo, setMemo] = useState(start?.memo ?? (against ? '' : from?.memo ?? ''));
  const first = start?.lines ?? from?.lines;
  const [lines, setLines] = useState<DraftLine[]>(() => (first?.length
    ? first.map((l) => ({
      id: nextId++, account: l.account_code, description: l.description, qty: trim0(l.qty), unit_price: price(l.unit_price), tax: l.tax_code_id ?? '',
    }))
    : [mkLine(mod), mkLine(mod), mkLine(mod)]));
  /** Bills: the vendor's tax amounts, where they differ from the computed. */
  const [overrides, setOverrides] = useState<TaxOverrides>(() => Object.fromEntries((start?.tax_overrides
    ?? (against && mod === 'ap' ? against.tax_breakdown : undefined) ?? []).map((x) => [x.code, plainUnits(toUnits(x.amount))])));
  const [gross, setGross] = useState('0');
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // One key per form: a retry after a lost response gets what the first one posted.
  const idemKey = useIdemKey(mod);
  const release = useLeaveGuard(touched);

  const taxOpts = useMemo(() => taxOptions(taxes.data), [taxes.data]);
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
  /** The account a party's lines start with: its own, where this side can use it. */
  const accountOf = (p?: Party) => {
    const a = p?.default_account;
    const own = a && postableAccounts(chart.accounts, { types: mod === 'ar' ? ['income'] : ['expense', 'asset'], bank: false }).some((x) => x.code === a);
    return own ? a : DEFAULT_ACCOUNT[mod];
  };
  const newLine = () => mkLine(mod, customer?.default_tax_code ?? '', accountOf(customer));
  const addLine = () => change((ls) => [...ls, newLine()]);

  /** Take the customer: untaxed lines get its default tax code, blank ones its account. */
  function takeCustomer(id: string) {
    setContact(id);
    // What was read from a file already says what is taxed, and where it goes.
    if (start) return;
    const p = customers.find((x) => x.id === id);
    const [was, account, tax] = [accountOf(customer), accountOf(p), p?.default_tax_code];
    setLines((ls) => ls.map((l) => ({ ...l, tax: l.tax || tax || '', account: isBlank(l) && l.account === was ? account : l.account })));
  }
  function pickCustomer(id: string) {
    setTouched(true);
    takeCustomer(id);
  }
  // Opened from a customer's page.
  const begun = useRef(false);
  useEffect(() => {
    if (!ready || begun.current) return;
    begun.current = true;
    if (party && !contact && customers.some((p) => p.id === party)) takeCustomer(party);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready]);

  // A customer with a credit limit: what it owes already.
  const limited = mod === 'ar' && !credit && customer?.credit_limit != null && currency === customer.currency ? customer.id : '';
  const [owes, setOwes] = useState<{ id: string; balance: string } | null>(null);
  useEffect(() => {
    if (!limited) return;
    let live = true;
    // Without an answer there is no warning; posting does not depend on it.
    partySummary(companyID, mod, limited).then((s) => live && setOwes({ id: limited, balance: s.balance })).catch(() => {});
    return () => { live = false; };
  }, [companyID, mod, limited]);
  const limit = toUnits(customer?.credit_limit);
  const after = owes && owes.id === limited && toUnits(gross) > 0n ? toUnits(owes.balance) + toUnits(gross) : 0n;

  /** Add the vendor printed on the file and take it. */
  async function addParty() {
    if (!start?.newParty || busy) return;
    setBusy(true);
    setError('');
    try {
      const p = await createParty(companyID, { ...start.newParty, currency });
      people.setData((l) => [...l, p]);
      setTouched(true);
      setContact(p.id);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
    setBusy(false);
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
    if (!ready) return t('load.wait');
    if (hasBadDate()) return t('ui.date.invalid');
    if (!date) return m('err.date');
    if (start && !contact) return t('intake.bill.needVendor');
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
      if (decimals(l.qty) > 4 || decimals(l.unit_price) > 4) return t('ar.err.decimals').replace('{n}', n);
    }
    if (!any) return m('err.lines');
    const tax = badTax(overrides);
    return tax ? t('doc.err.tax').replace('{code}', tax) : fx.problem;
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
      const twice = onPost ? '' : await enteredBefore();
      if (twice && !(await confirm({
        title: m('twice').replace('{ref}', reference.trim()), body: m('twiceBody').replace('{no}', twice), confirmLabel: m('twiceGo'),
      }))) {
        setBusy(false);
        return;
      }
      // An untouched number is left to the server, so two people entering
      // documents at once each get their own.
      const doc: DocRequest = {
        no: number.no.trim(),
        goOn: number.goOn,
        party_id: contact,
        currency,
        exchange_rate: fx.value,
        date,
        due_date: credit ? undefined : due,
        reference: reference.trim(),
        memo: memo.trim(),
        lines: lines.filter((l) => !isBlank(l)).map((l) => ({
          account_code: l.account,
          description: l.description.trim(),
          qty: l.qty.replace(/,/g, '').trim() || '1',
          unit_price: l.unit_price.replace(/,/g, '').trim(),
          tax_code_id: l.tax || undefined,
        })),
        tax_overrides: Object.entries(overrides).map(([code, amount]) => ({ code, amount })),
      };
      if (onPost) {
        if (!(await onPost(doc))) setBusy(false);
        return;
      }
      const res = await postDoc(companyID, mod, kind, { ...doc, source_id: against?.id, idempotency_key: idemKey.current });
      release();
      toast.success(m(`posted.${kind}`).replace('{no}', res.no)
        .replace('{amt}', `${fmtUnits(toUnits(res.total))} ${currency}`));
      if (another) onAnother?.();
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
    const another = e.shiftKey && !!onAnother;
    setTimeout(() => postRef.current(another), 0);
  }

  const off = start ? toUnits(gross) - toUnits(start.printed) : 0n;
  const picker = { inGrid: true };
  return (
    <section className="card entry-card" data-create={CREATE[mod][kind]} onKeyDownCapture={onKey} onInput={() => setError('')}>
      {against && <p className="je-correct ar-note">{m('creditFor').replace('{no}', against.no)}</p>}
      <div className="entry-head ar-head">
        <div className="fld grow">
          <span>{t(mod === 'ar' ? 'party.customer' : 'party.vendor')}</span>
          <Combobox value={contact} onChange={pickCustomer} options={customerOpts} emptyLabel={m('noParty')}
            placeholder={t('search.typeParty')} ariaLabel={t(mod === 'ar' ? 'party.customer' : 'party.vendor')} disabled={!!against} />
          {start?.newParty && !contact && (
            <button type="button" className="link doc-newparty" disabled={busy} onClick={addParty}>
              <Plus size={14} aria-hidden /> {t('intake.bill.addVendor').replace('{n}', start.newParty.name)}
            </button>
          )}
        </div>
        <DocNumberField companyID={companyID} mod={mod} kind={kind} date={date} value={number}
          onChange={(v) => { setNumber(v); setTouched(true); }} />
        <div className="fld ar-f">
          <span>{t('doc.date')}</span>
          <DatePicker value={date} onChange={(v) => { setDate(v); setTouched(true); }} ariaLabel={t('doc.date')} />
        </div>
        {!credit && (
          <div className="fld ar-f">
            <span>{t('doc.due')}</span>
            <DatePicker value={due} onChange={(v) => { setDue(v); setTouched(true); }} ariaLabel={t('doc.due')} />
          </div>
        )}
        <div className="fld ar-cur">
          <span>{t('ledger.currency')}</span>
          <Select value={currency} onChange={(v) => { setCurrency(v); setTouched(true); }} ariaLabel={t('ledger.currency')} disabled={!!against || cur.codes.length <= 1}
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
              title: m('lineAcct'), width: start ? 170 : 240, get: (l) => l.account,
              render: (l) => (
                <Combobox {...picker} value={l.account} onChange={(v) => (v === l.account ? undefined : update(l.id, { account: v }))}
                  options={accountOpts} placeholder={t('search.typeAcct')} ariaLabel={m('lineAcct')} />
              ),
            },
            { title: m('desc'), className: 'grow', get: (l) => l.description, set: (l, v) => update(l.id, { description: v }), kind: 'text' },
            { title: t('doc.qty'), className: 'num', width: start ? 60 : 80, get: (l) => l.qty, set: (l, v) => update(l.id, { qty: v }), kind: 'int', placeholder: '1' },
            { title: t('doc.price'), className: 'num', width: start ? 86 : 120, get: (l) => l.unit_price, set: (l, v) => update(l.id, { unit_price: v }), kind: 'amount', placeholder: '0.00' },
            {
              title: t('doc.tax'), width: start ? 110 : 170, get: (l) => l.tax,
              render: (l) => (
                <Combobox {...picker} value={l.tax} onChange={(v) => (v === l.tax ? undefined : update(l.id, { tax: v }))}
                  options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} ariaLabel={t('doc.tax')} />
              ),
            },
            { title: t('doc.amount'), className: 'num', width: start ? 86 : 120, get: (l) => (isBlank(l) ? '' : fmtUnits(toUnits(lineAmount(l.qty, l.unit_price)))) },
          ]}
        />
      </div>

      <div className="ar-under">
        <div>
          <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
          <span className="muted small">{t('common.pasteHint')}</span>
        </div>
        <DocTax companyID={companyID} date={date} currency={currency} lines={taxLines} onTotal={setGross} full
          overrides={mod === 'ap' ? overrides : undefined} onOverrides={mod === 'ap' ? (o) => { setOverrides(o); setTouched(true); } : undefined} />
      </div>

      {after > limit && limited && (
        <p className="je-warn" role="status">
          {t('party.overLimit').replace('{limit}', fmtUnits(limit)).replace('{balance}', fmtUnits(toUnits(owes?.balance))).replace('{after}', `${fmtUnits(after)} ${currency}`)}
        </p>
      )}
      <LoadProblem of={needs} />
      <ActionError text={error} />
      <div className="entry-actions ar-actions">
        <Link className="ghost" to={against ? `/c/${companyID}/${mod}/${COLL[mod].docs}/${against.id}` : list}>{t('common.cancel')}</Link>
        <div className="totals">
          <span className="lbl">{t('doc.grandTotal')}</span>
          <b>{fmtUnits(toUnits(gross))} {currency}</b>
          {fx.foreign && <span className="muted small">≈ {fx.inBase(toUnits(gross)) || '—'}</span>}
          {start && (off === 0n
            ? <Badge tone="success">{t('intake.bill.agrees')}</Badge>
            : <Badge tone="error">{t('intake.bill.off').replace('{t}', fmtUnits(toUnits(start.printed))).replace('{d}', fmtUnits(off < 0n ? -off : off))}</Badge>)}
        </div>
        {onAnother && <button onClick={() => post(true)} disabled={busy || !ready} title="Ctrl+Shift+Enter">{t('je.postNew')}</button>}
        <button className="primary" onClick={() => post(false)} disabled={busy || !ready} title="Ctrl+Enter">{t(busy ? 'ledger.posting' : onPost ? 'intake.bill.approve' : 'ledger.post')}</button>
      </div>
    </section>
  );
}
