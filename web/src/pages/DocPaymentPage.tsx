import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { listParties } from '../lib/api';
import { COLL, CREATE, openDocs, postPayment, useDocText, type DocRow, type Mod } from '../lib/docs';
import { cashAccounts, payFromAccounts, roleAccount, useChartAccounts } from '../lib/accounts';
import { nextCheque, useChequeBooks } from '../lib/cheques';
import { useCompanyCurrencies } from '../lib/currencies';
import { todayStr } from '../lib/fiscalYear';
import { allReady, useNeeded } from '../lib/needed';
import { useLang, type TKey } from '../lib/i18n';
import { useIdemKey } from '../lib/idempotency';
import { useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { hasBadDate } from '../lib/validity';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { usePageTitle } from '../lib/pageTitle';
import { partyPath } from '../lib/parties';
import { partyOptions } from '../lib/partyLabel';
import type { Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { useRefreshOnFocus } from '../lib/refresh';
import { DocNumberField } from '../components/DocNumberField';
import { RateField, useExchangeRate } from '../components/ExchangeRate';
import LoadProblem from '../components/LoadProblem';
import { Combobox, DatePicker, Select, toast } from '../ui';
import ActionError from '../components/ActionError';

const METHODS = ['', 'cash', 'cheque', 'transfer', 'card', 'other'] as const;

/** Receive or make a payment and apply it to invoices or bills (?doc=<id> starts with one ticked, ?party=<id> with a customer or vendor). */
export default function DocPaymentPage({ mod }: { mod: Mod }) {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const { company } = useCompany(companyID);
  const [round, setRound] = useState(0);
  const invoice = params.get('doc') ?? '';
  /** Opened from a customer's or vendor's page. */
  const party = params.get('party') ?? '';
  usePageTitle(m('new.payments'), company?.Name);
  return (
    <div className="page">
      <main className="content je-page ar-form">
        <header className="page-head">
          <Link className="ghost back-link" to={party ? partyPath(companyID, mod, party) : `/c/${companyID}/${mod}`}><ArrowLeft size={14} /> {party ? t(mod === 'ar' ? 'party.customer' : 'party.vendor') : m('back')}</Link>
          <h1>{m('new.payments')}</h1>
        </header>
        <Form key={`${invoice}|${round}`} mod={mod} companyID={companyID} invoice={round === 0 ? invoice : ''} party={party} onAnother={() => setRound((n) => n + 1)} />
      </main>
    </div>
  );
}

function Form({ mod, companyID, invoice, party, onAnother }: { mod: Mod; companyID: string; invoice: string; party: string; onAnother: () => void }) {
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const people = useNeeded(async () => (await listParties(companyID, mod === 'ar' ? 'customer' : 'vendor')) ?? [], [] as Party[], [companyID, mod]);
  const open = useNeeded(() => openDocs(companyID, mod), [] as DocRow[], [companyID, mod]);
  const { data: customers } = people;
  const needs = [chart, cur, people, open];
  const ready = allReady(needs);

  const [contact, setContact] = useState('');
  const [number, setNumber] = useState({ no: '', goOn: false });
  const [date, setDate] = useState(todayStr);
  const [currencyPick, setCurrency] = useState('');
  const [accountPick, setAccount] = useState('');
  const [method, setMethod] = useState('');
  /** null: not typed; a vendor cheque then takes the account's next number. */
  const [referenceTyped, setReference] = useState<string | null>(null);
  const { books, reload: reloadBooks } = useChequeBooks(companyID);
  const [memo, setMemo] = useState('');
  /** null: the sum of what is applied below. */
  const [typed, setTyped] = useState<string | null>(null);
  const [applied, setApplied] = useState<Record<string, string>>({});
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const idemKey = useIdemKey(mod);
  const release = useLeaveGuard(touched);

  // Back after a while: what is open by now. What was typed stays.
  useRefreshOnFocus(() => {
    if (busy) return;
    needs.forEach((n) => n.reload());
    reloadBooks();
  });

  // Start with the document this was opened for.
  const begun = useRef(false);
  useEffect(() => {
    const first = open.data.find((i) => i.id === invoice);
    if (!first || begun.current) return;
    begun.current = true;
    setContact(first.party_id);
    setCurrency(first.currency);
    setApplied({ [first.id]: plainUnits(toUnits(first.left)) });
  }, [open.data, invoice]);
  useEffect(() => {
    if (!party || begun.current || !people.data.some((p) => p.id === party)) return;
    begun.current = true;
    setContact(party);
  }, [people.data, party]);

  const customer = customers.find((p) => p.id === contact);
  const mine = useMemo(() => open.data.filter((i) => !contact || i.party_id === contact), [open.data, contact]);
  // Without a choice: the currency the customer owes in, else the customer's own.
  const currency = currencyPick
    || (contact && mine.length > 0 && !mine.some((i) => i.currency === cur.base) ? mine[0].currency : '')
    || (contact && mine.length === 0 && customer && cur.codes.includes(customer.currency) ? customer.currency : '')
    || cur.base;
  const fx = useExchangeRate(companyID, currency, cur.base, date);
  const docs = useMemo(() => mine.filter((i) => i.currency === currency)
    .sort((a, b) => (a.due_date || a.date).localeCompare(b.due_date || b.date) || a.no.localeCompare(b.no)), [mine, currency]);
  const sum = docs.reduce((s, d) => s + toUnits(applied[d.id]), 0n);
  const amount = typed === null ? sum : toUnits(typed);
  const left = amount - sum;
  const accounts = (mod === 'ar' ? cashAccounts : payFromAccounts)(chart.accounts, currency, cur.base);
  const usual = roleAccount(chart.accounts, mod === 'ar' ? 'undeposited_funds' : 'default_cash');
  const account = accounts.some((a) => a.code === accountPick) ? accountPick : usual;
  const ourCheque = mod === 'ap' && method === 'cheque';
  const reference = referenceTyped ?? (ourCheque ? nextCheque(books, account) : '');
  const refLabel = ourCheque ? t('cheque.number') : m('refNo');
  const customerOpts = useMemo(() => partyOptions(customers, t('party.bothMark')), [customers, t]);

  function pickCustomer(id: string) {
    setTouched(true);
    setContact(id);
    setCurrency('');
    setApplied({});
  }

  /** Tick an invoice: pay it in full, or with what is left of a typed amount. */
  function toggle(d: DocRow, on: boolean) {
    setTouched(true);
    if (on && !contact && d.party_id) {
      setContact(d.party_id);
      setCurrency(d.currency);
    }
    setApplied((prev) => {
      const next = { ...prev };
      if (!on) {
        delete next[d.id];
        return next;
      }
      const bal = toUnits(d.left);
      const amt = typed === null || left <= 0n || left > bal ? bal : left;
      next[d.id] = plainUnits(amt);
      return next;
    });
  }

  /** Spread the typed amount over the invoices, oldest due first; else pay them all. */
  function fill() {
    setTouched(true);
    let rest = typed === null ? null : toUnits(typed);
    const next: Record<string, string> = {};
    for (const d of docs) {
      const bal = toUnits(d.left);
      const amt = rest === null || bal < rest ? bal : rest;
      if (amt <= 0n) break;
      next[d.id] = plainUnits(amt);
      if (rest !== null) rest -= amt;
    }
    setApplied(next);
  }

  function problem(): string {
    if (!ready) return t('load.wait');
    if (hasBadDate()) return t('ui.date.invalid');
    if (!date) return m('err.date');
    if (amount <= 0n || (typed !== null && !/^\s*\d*[\d,]*\.?\d*\s*$/.test(typed))) return m('err.amount');
    const over = docs.find((d) => toUnits(applied[d.id]) > toUnits(d.left) || toUnits(applied[d.id]) < 0n);
    if (over) return m('overOpen').replace('{no}', over.no);
    if (left < 0n) return m('overApplied').replace('{x}', fmtUnits(-left));
    return fx.problem;
  }

  async function post(another: boolean) {
    if (busy) return;
    const p = problem();
    setError(p);
    if (p) return;
    setBusy(true);
    try {
      const allocations = docs.filter((d) => toUnits(applied[d.id]) > 0n)
        .map((d) => ({ doc_id: d.id, amount: plainUnits(toUnits(applied[d.id]), 4) }));
      const res = await postPayment(companyID, mod, {
        no: number.no.trim(),
        goOn: number.goOn,
        party_id: contact,
        currency,
        exchange_rate: fx.value,
        date,
        amount: plainUnits(amount, 4),
        allocations,
        account_code: account,
        method,
        reference: reference.trim(),
        memo: memo.trim(),
        idempotency_key: idemKey.current,
      });
      release();
      toast.success(m('posted.payments').replace('{no}', res.no).replace('{amt}', `${fmtUnits(toUnits(res.total))} ${currency}`));
      if (another) onAnother();
      else navigate(`/c/${companyID}/${mod}/${COLL[mod].payments}/${res.id}`, { replace: true });
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
      if (ourCheque) reloadBooks();
      setBusy(false);
    }
  }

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
  const text = (set: (v: string) => void) => (e: { target: { value: string } }) => {
    set(e.target.value);
    setTouched(true);
  };
  const all = docs.length > 0 && docs.every((d) => toUnits(applied[d.id]) > 0n);

  return (
    <section className="card entry-card" data-create={CREATE[mod].payments} onKeyDownCapture={onKey} onInput={() => setError('')}>
      <div className="entry-head ar-head">
        <div className="fld grow">
          <span>{t(mod === 'ar' ? 'party.customer' : 'party.vendor')}</span>
          <Combobox value={contact} onChange={pickCustomer} options={customerOpts} emptyLabel={m('noParty')}
            placeholder={t('search.typeParty')} ariaLabel={t(mod === 'ar' ? 'party.customer' : 'party.vendor')} />
        </div>
        <DocNumberField companyID={companyID} mod={mod} kind="payments" date={date} value={number}
          onChange={(v) => { setNumber(v); setTouched(true); }} />
        <div className="fld ar-f">
          <span>{m('payDate')}</span>
          <DatePicker value={date} onChange={(v) => { setDate(v); setTouched(true); }} ariaLabel={m('payDate')} />
        </div>
        <div className="fld ar-f">
          <span>{m('amountPaid')}</span>
          <input className="num" inputMode="decimal" placeholder="0.00" aria-label={m('amountPaid')} autoComplete="off"
            value={typed ?? (sum > 0n ? plainUnits(sum) : '')}
            onChange={(e) => { setTouched(true); setTyped(e.target.value === '' ? null : e.target.value); }} />
        </div>
        <div className="fld ar-cur">
          <span>{t('ledger.currency')}</span>
          <Select value={currency} onChange={(v) => { setCurrency(v); setApplied({}); setTouched(true); }} ariaLabel={t('ledger.currency')} disabled={cur.codes.length <= 1}
            options={(cur.codes.includes(currency) ? cur.codes : [currency, ...cur.codes]).map((c) => ({ value: c, label: c }))} />
        </div>
      </div>
      <div className="entry-head ar-head">
        <div className="fld ar-ref">
          <span>{m('cashAcct')}</span>
          <Select value={account} onChange={(v) => { setAccount(v); setTouched(true); }} ariaLabel={m('cashAcct')}
            options={accounts.map((a) => ({ value: a.code, label: `${a.code} · ${a.name}${a.currency !== cur.base ? ` (${a.currency})` : ''}` }))} />
        </div>
        <div className="fld ar-f">
          <span>{m('method')}</span>
          <Select value={method} onChange={(v) => { setMethod(v); setTouched(true); }} ariaLabel={m('method')}
            options={METHODS.map((m) => ({ value: m, label: t(`ar.method.${m || 'none'}` as TKey) }))} />
        </div>
        <div className="fld ar-f">
          <span>{refLabel}</span>
          <input value={reference} onChange={text(setReference)} aria-label={refLabel} inputMode={ourCheque ? 'numeric' : undefined} autoComplete="off" {...NO_AUTOFILL} />
        </div>
        <div className="fld grow">
          <span>{m('memo')}</span>
          <input value={memo} onChange={text(setMemo)} aria-label={m('memo')} autoComplete="off" />
        </div>
        <RateField fx={fx} onTouched={() => setTouched(true)} />
      </div>

      <div className="list-head ar-open-head">
        <h3>{m('outstanding')}</h3>
        {docs.length > 0 && (
          <span className="ar-open-tools">
            <button className="ghost" onClick={fill} disabled={typed !== null && toUnits(typed) <= 0n}>{t('alloc.auto')}</button>
            <button className="ghost" onClick={() => setApplied({})} disabled={sum === 0n}>{t('alloc.clear')}</button>
          </span>
        )}
      </div>
      {!contact && docs.length > 0 && <p className="muted small">{m('pickParty')}</p>}
      <table className="report journal">
        <thead>
          <tr>
            <th className="ar-check">
              <input type="checkbox" checked={all} disabled={!contact || docs.length === 0} aria-label={m('selectAll')} title={m('selectAll')}
                onChange={(e) => { setTouched(true); setApplied(e.target.checked ? Object.fromEntries(docs.map((d) => [d.id, plainUnits(toUnits(d.left))])) : {}); }} />
            </th>
            <th>{m('no.docs')}</th>
            {!contact && <th>{t(mod === 'ar' ? 'party.customer' : 'party.vendor')}</th>}
            <th>{t('doc.date')}</th>
            <th>{t('doc.due')}</th>
            <th className="num">{m('original')}</th>
            <th className="num">{m('openBalance')}</th>
            <th className="num">{m('payment')}</th>
          </tr>
        </thead>
        <tbody>
          {docs.length === 0 && <tr><td colSpan={8} className="muted">{open.ready ? m('noOutstanding') : open.error ? '—' : t('common.loading')}</td></tr>}
          {docs.map((d) => {
            const on = toUnits(applied[d.id]) !== 0n;
            const over = toUnits(applied[d.id]) > toUnits(d.left);
            return (
              <tr key={d.id} className={on ? 'row-active' : ''}>
                <td className="ar-check"><input type="checkbox" checked={on} aria-label={d.no} onChange={(e) => toggle(d, e.target.checked)} /></td>
                <td><Link to={`/c/${companyID}/${mod}/${COLL[mod].docs}/${d.id}`}>{d.no}</Link>{mod === 'ap' && d.reference && <span className="muted small"> · {d.reference}</span>}</td>
                {!contact && <td>{d.party_name || '—'}</td>}
                <td>{d.date}</td>
                <td className={d.due_date && d.due_date < todayStr() ? 'ar-late' : ''}>{d.due_date || '—'}</td>
                <td className="num">{fmtUnits(toUnits(d.total))}</td>
                <td className="num">{fmtUnits(toUnits(d.left))}</td>
                <td className="num">
                  <input className={`num w-120 ${over ? 'invalid' : ''}`} inputMode="decimal" placeholder="0.00" autoComplete="off"
                    aria-label={`${d.no} ${m('payment')}`} title={over ? t('alloc.overBalance') : undefined}
                    value={applied[d.id] ?? ''}
                    onChange={(e) => {
                      const v = e.target.value;
                      setTouched(true);
                      if (!contact && d.party_id && toUnits(v) > 0n) {
                        setContact(d.party_id);
                        setCurrency(d.currency);
                      }
                      setApplied((prev) => ({ ...prev, [d.id]: v }));
                    }} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      <div className="ar-under">
        <span />
        <div className="doc-tax">
          <div className="doc-tax-row"><span className="lbl">{m('toApply')}</span><span className="amt">{fmtUnits(sum)}</span></div>
          {left > 0n && <div className="doc-tax-row"><span className="lbl">{m('toCredit')}</span><span className="amt">{fmtUnits(left)}</span></div>}
          {left < 0n && <div className="doc-tax-row ar-late">{m('overApplied').replace('{x}', fmtUnits(-left))}</div>}
        </div>
      </div>

      <LoadProblem of={needs} />
      <ActionError text={error} />
      <div className="entry-actions ar-actions">
        <Link className="ghost" to={invoice ? `/c/${companyID}/${mod}/${COLL[mod].docs}/${invoice}` : party ? partyPath(companyID, mod, party) : `/c/${companyID}/${mod}`}>{t('common.cancel')}</Link>
        <div className="totals">
          <span className="lbl">{m('amountPaid')}</span>
          <b>{fmtUnits(amount)} {currency}</b>
          {fx.foreign && <span className="muted small">≈ {fx.inBase(amount) || '—'}</span>}
        </div>
        <button onClick={() => post(true)} disabled={busy || !ready} title="Ctrl+Shift+Enter">{t('je.postNew')}</button>
        <button className="primary" onClick={() => post(false)} disabled={busy || !ready} title="Ctrl+Enter">{t(busy ? 'ledger.posting' : 'ledger.post')}</button>
      </div>
    </section>
  );
}
