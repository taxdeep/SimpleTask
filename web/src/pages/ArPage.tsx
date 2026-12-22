import { useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { listARInvoices, listARReceipts, listParties, listTaxCodes, postARInvoice, postARReceipt } from '../lib/api';
import { addMonths, todayStr } from '../lib/fiscalYear';
import { useFiscalYear } from '../lib/useFiscalYear';
import type { ARLine, InvoiceListItem, Party, ReceiptListItem } from '../lib/types';
import type { TaxCode } from '../lib/api';
import { useLang } from '../lib/i18n';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import { useCompanyCurrencies } from '../lib/currencies';
import { cashAccounts, postableOptions, roleAccount, useChartAccounts } from '../lib/accounts';
import { rank } from '../lib/search';
import Combobox from '../components/Combobox';
import ListFilter, { useListFilter } from '../components/ListFilter';
import LineGrid, { fmtAmount, parseAmount } from '../components/LineGrid';
import DocTax, { lineAmount } from '../components/DocTax';
import AllocationPanel, { type OpenDoc } from '../components/AllocationPanel';
import { AllocStatusBadge, DocStatusBadge } from '../components/StatusBadge';
import { fmtUnits, toUnits } from '../lib/money';

/** One editable AR invoice line. */
interface DraftLine {
  id: number;
  account: string;
  description: string;
  qty: string;
  unit_price: string;
  tax: string;
}
let nextId = 1;
function mkLine(tax = ''): DraftLine {
  return { id: nextId++, account: '4000', description: '', qty: '1', unit_price: '', tax };
}

/** Excel-style AR entry screen (QuickBooks/Sage-like dense invoice grid). */
export default function ArPage(_props: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { year } = useFiscalYear(companyID);
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const [invoices, setInvoices] = useState<InvoiceListItem[]>([]);
  const [receipts, setReceipts] = useState<ReceiptListItem[]>([]);
  const [customers, setCustomers] = useState<Party[]>([]);
  const [contactId, setContactId] = useState('');
  // The document total with tax, from the tax preview.
  const [gross, setGross] = useState('0');

  const [invNo, setInvNo] = useState('');
  const [invDate, setInvDate] = useState(() => todayStr());
  const [dueDate, setDueDate] = useState(() => addMonths(todayStr(), 1));
  // The document currency: the base until another enabled one is picked.
  const [currencyPick, setCurrency] = useState('');
  const currency = currencyPick || cur.base;
  const [lines, setLines] = useState<DraftLine[]>([mkLine()]);
  const [lastInvoiceID, setLastInvoiceID] = useState('');
  const [rcptNo, setRcptNo] = useState('');
  const [rcptContactId, setRcptContactId] = useState('');
  const [rcptAmount, setRcptAmount] = useState('');
  const [rcptDate, setRcptDate] = useState(() => todayStr());
  // The account the money goes through; '' = the role default.
  const [rcptAccount, setRcptAccount] = useState('');
  const [error, setError] = useState('');
  // A failed load shows in the page's error area instead of an empty list (A-22).
  const loadFailed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  const [okMsg, setOkMsg] = useState('');
  const [busy, setBusy] = useState(false);
  // Allocation panel: which receipt, whether to pre-fill a suggestion.
  const [allocFor, setAllocFor] = useState('');
  const [allocAuto, setAllocAuto] = useState(false);
  const allocRef = useRef<HTMLDivElement>(null);

  const incomeOptions = useMemo(() => postableOptions(chart.accounts, { types: ['income', 'expense'], bank: false }), [chart.accounts]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  const customersOpts = useMemo(() => partyOptions(customers, t('party.bothMark')), [customers, t]);
  // List filter (?q=), also how the global search lands on a document.
  const [q, setQ, listRef] = useListFilter<HTMLElement>();
  const shownInvoices = useMemo(() => rank(invoices, q, (i) => [i.invoice_no, i.contact_name, i.issue_date, i.due_date, i.status, i.total]), [invoices, q]);
  const shownReceipts = useMemo(() => rank(receipts, q, (r) => [r.payment_no, r.contact_name, r.payment_date, r.status, r.amount]), [receipts, q]);

  /** Reload invoices and receipts (balances change with every allocation). */
  function reloadDocs() {
    return Promise.all([
      listARInvoices(companyID).then((x) => setInvoices(x ?? [])).catch(loadFailed),
      listARReceipts(companyID).then((x) => setReceipts(x ?? [])).catch(loadFailed),
    ]);
  }

  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(loadFailed);
    listParties(companyID, 'customer').then((x) => setCustomers(x ?? [])).catch(loadFailed);
    reloadDocs();
    setAllocFor('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  const openDocs = useMemo<OpenDoc[]>(() => invoices.map((i) => ({
    id: i.id, no: i.invoice_no, date: i.issue_date, due: i.due_date, partyId: i.contact_id,
    partyName: i.contact_name, currency: i.currency, total: i.total, balance: i.balance,
  })), [invoices]);
  const allocReceipt = receipts.find((r) => r.id === allocFor);
  // The invoice just posted, if the receipt being entered can be applied to it.
  const lastInvoice = invoices.find((i) => i.id === lastInvoiceID);
  const applyToLast = !!lastInvoice && toUnits(lastInvoice.balance) > 0n &&
    lastInvoice.currency === currency && (lastInvoice.contact_id || '') === rcptContactId;

  function openAlloc(id: string, auto: boolean) {
    setAllocFor(id);
    setAllocAuto(auto);
    setTimeout(() => allocRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 50);
  }

  const total = lines.reduce((s, l) => s + parseAmount(l.unit_price) * parseAmount(l.qty), 0);

  function update(id: number, patch: Partial<DraftLine>) {
    setLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  }

  // New lines start with the party's default tax code.
  const defaultTax = customers.find((p) => p.id === contactId)?.default_tax_code ?? '';
  const taxLines = useMemo(() => lines.map((l) => ({ amount: lineAmount(l.qty, l.unit_price), tax_code: l.tax })), [lines]);

  /** Pick the party; untaxed lines take its default tax code. */
  function pickParty(id: string) {
    setContactId(id);
    const tax = customers.find((p) => p.id === id)?.default_tax_code;
    if (tax) setLines((ls) => ls.map((l) => (l.tax ? l : { ...l, tax })));
  }

  function addLine() {
    setLines((ls) => [...ls, mkLine(defaultTax)]);
  }

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Column order matches
   * the visual grid: account, description, qty, unit_price, tax. The grid is
   * grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setLines((ls) => {
      const need = startRow + data.length;
      const next = ls.slice();
      while (next.length < need) next.push(mkLine());
      data.forEach((rowVals, i) => {
        const target = next[startRow + i];
        if (!target) return;
        if (rowVals[0] !== undefined) target.account = rowVals[0].trim() || target.account;
        if (rowVals[1] !== undefined) target.description = rowVals[1].trim();
        if (rowVals[2] !== undefined) target.qty = rowVals[2].trim() || '1';
        if (rowVals[3] !== undefined) target.unit_price = rowVals[3].trim();
        if (rowVals[4] !== undefined) target.tax = rowVals[4].trim();
      });
      return next;
    });
  }

  /** Fill handle: copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    const field = ['account', 'description', 'qty', 'unit_price', 'tax'][col];
    if (!field) return;
    setLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkLine());
      for (let i = startRow + 1; i <= endRow; i++) {
        next[i] = { ...next[i], [field]: value };
      }
      return next;
    });
  }

  async function handleInvoice() {
    setError(''); setOkMsg('');
    if (!invNo) { setError(t('ar.invNoRequired')); return; }
    if (lines.some((l) => !l.account || !l.unit_price)) { setError(t('misc.lineRequired')); return; }
    setBusy(true);
    try {
      const res = await postARInvoice(companyID, {
        invoice_no: invNo,
        contact_id: contactId || undefined,
        currency,
        issue_date: invDate,
        due_date: dueDate,
        idempotency_key: `ar:inv:${invNo}`,
        lines: lines.map<ARLine>((l) => ({
          account_code: l.account,
          description: l.description,
          qty: l.qty || '1',
          unit_price: l.unit_price || '0',
          tax_code_id: l.tax || undefined,
        })),
      });
      setOkMsg(t('ar.invoicePosted').replace('{no}', res.InvoiceNo).replace('{total}', res.Total).replace('{gl}', res.GLEntryID.slice(0, 8)));
      setLastInvoiceID(res.ID);
      setRcptContactId(contactId);
      setRcptAmount(res.Total);
      setRcptNo(`RCPT-${res.InvoiceNo}`);
      setInvNo('');
      setLines([mkLine(defaultTax)]);
      reloadDocs();
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleReceipt() {
    setError(''); setOkMsg('');
    if (!rcptNo || !rcptAmount) { setError(t('ar.rcptRequired')); return; }
    setBusy(true);
    try {
      const res = await postARReceipt(companyID, {
        payment_no: rcptNo,
        contact_id: rcptContactId || undefined,
        currency,
        payment_date: rcptDate,
        amount: rcptAmount,
        // Apply straight to the invoice just posted (the server caps it at its
        // balance); anything left is offered in the allocation panel.
        invoice_id: applyToLast ? lastInvoiceID : undefined,
        account_code: (rcptAccount || roleAccount(chart.accounts, 'undeposited_funds')) || undefined,
        idempotency_key: `ar:rcpt:${rcptNo}`,
      });
      const left = toUnits(res.Amount) - toUnits(res.Allocated);
      setOkMsg(`${t('ar.receiptPosted').replace('{no}', res.PaymentNo)} · ${fmtUnits(toUnits(res.Amount))} · ${t('alloc.allocated')} ${fmtUnits(toUnits(res.Allocated))}` +
        (left > 0n ? ` · ${t('alloc.leftAfter').replace('{amt}', fmtUnits(left))}` : ''));
      setRcptNo(''); setRcptAmount(''); setLastInvoiceID('');
      await reloadDocs();
      if (left > 0n) openAlloc(res.ID, true);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('ar.receiptFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content ledger-grid">
        <section className="card entry-card" data-create="invoice">
          <div className="entry-head">
            <div className="fld">
              <span>{t('inv.no')}</span>
              <input value={invNo} onChange={(e) => setInvNo(e.target.value)} placeholder="INV-001" className="w-120" />
            </div>
            <div className="fld grow">
              <span>{t('party.customer')}</span>
              <Combobox value={contactId} onChange={pickParty} options={customersOpts} emptyLabel={t('party.select')} placeholder={t('search.typeParty')} noMatchText={t('search.noMatch')} />
            </div>
            <div className="fld">
              <span>{t('doc.date')}</span>
              <input type="date" value={invDate} onChange={(e) => setInvDate(e.target.value)} className="w-120" />
            </div>
            <div className="fld">
              <span>{t('doc.due')}</span>
              <input type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} className="w-120" />
            </div>
            <div className="fld">
              <span>{t('ledger.currency')}</span>
              <select value={currency} onChange={(e) => setCurrency(e.target.value)} className="w-80">
                {cur.codes.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </div>
          </div>

          <LineGrid
            rows={lines}
            keyOf={(l) => String(l.id)}
            onRemove={(idx) => setLines((ls) => (ls.length > 1 ? ls.filter((x) => x.id !== lines[idx].id) : ls))}
            onEnterNewLine={addLine}
            onPasteGrid={pasteGrid}
            onFillDown={fillDown}
            cols={[
              {
                title: t('ar.incomeAcct'),
                width: 220,
                get: (l) => l.account,
                render: (l) => (
                  <Combobox className="cell" arrowOpens={false} value={l.account} onChange={(v) => update(l.id, { account: v })} options={incomeOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
                ),
              },
              {
                title: t('ar.desc'),
                className: 'grow',
                get: (l) => l.description,
                set: (l, v) => update(l.id, { description: v }),
                kind: 'text',
              },
              {
                title: t('doc.qty'),
                className: 'num',
                width: 70,
                get: (l) => l.qty,
                set: (l, v) => update(l.id, { qty: v }),
                kind: 'int',
                placeholder: '1',
              },
              {
                title: t('doc.price'),
                className: 'num',
                width: 110,
                get: (l) => l.unit_price,
                set: (l, v) => update(l.id, { unit_price: v }),
                kind: 'amount',
                placeholder: '0.00',
              },
              {
                title: t('doc.tax'),
                width: 140,
                get: (l) => l.tax,
                render: (l) => (
                  <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => update(l.id, { tax: v })} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                ),
              },
              {
                title: t('doc.amount'),
                className: 'num',
                width: 100,
                get: (l) => fmtAmount(parseAmount(l.unit_price) * parseAmount(l.qty)),
              },
            ]}
            footer={(col) => {
              if (col.title === t('doc.amount')) return fmtAmount(total);
              if (col.title === t('ar.incomeAcct')) return `${t('doc.total')}:`;
              return null;
            }}
          />

          <DocTax companyID={companyID} date={invDate} currency={currency} lines={taxLines} onTotal={setGross} />

          <div className="entry-actions">
            <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
            <span className="muted small">{t('common.pasteHint')}</span>
            <div className="totals">
              <span className="lbl">{t('doc.grandTotal')}</span>
              <b>{fmtUnits(toUnits(gross))} {currency}</b>
            </div>
            <button className="primary" onClick={handleInvoice} disabled={busy}>
              {busy ? t('ledger.posting') : t('ar.postInvoice')}
            </button>
          </div>
        </section>

        <section className="card" data-create="receipt">
          <h2>{t('ar.registerReceipt')}</h2>
          <div className="form-row">
            <label>{t('ar.receiptNo')}<input value={rcptNo} onChange={(e) => setRcptNo(e.target.value)} placeholder="RCPT-001" /></label>
            <label className="grow">{t('party.customer')}
              <Combobox value={rcptContactId} onChange={setRcptContactId} options={customersOpts} emptyLabel={t('party.select')} placeholder={t('search.typeParty')} noMatchText={t('search.noMatch')} />
            </label>
            <label>{t('ar.receiptDate')}<input type="date" value={rcptDate} onChange={(e) => setRcptDate(e.target.value)} /></label>
            <label>{t('doc.amount')}<input value={rcptAmount} onChange={(e) => setRcptAmount(e.target.value)} placeholder="0.00" /></label>
            <label>{t('ar.depositTo')}
              <select value={rcptAccount || roleAccount(chart.accounts, 'undeposited_funds')} onChange={(e) => setRcptAccount(e.target.value)}>
                {cashAccounts(chart.accounts, currency, cur.base).map((a) => (
                  <option key={a.code} value={a.code}>{a.code} · {a.name}{a.currency !== cur.base ? ` (${a.currency})` : ''}</option>
                ))}
              </select>
            </label>
          </div>
          {applyToLast && <p className="muted">{t('alloc.applyTo').replace('{doc}', lastInvoice!.invoice_no)}</p>}
          <div className="form-row">
            <button className="primary" onClick={handleReceipt} disabled={busy}>{t('ar.postReceipt')}</button>
          </div>

          {error && <div className="error">{error}</div>}
          {okMsg && <div className="ok">{okMsg}</div>}
        </section>

        <div ref={allocRef}>
          {allocReceipt && (
            <AllocationPanel
              companyID={companyID}
              mod="ar"
              payment={{
                id: allocReceipt.id, no: allocReceipt.payment_no, partyId: allocReceipt.contact_id,
                partyName: allocReceipt.contact_name, currency: allocReceipt.currency,
                amount: allocReceipt.amount, unallocated: allocReceipt.unallocated,
              }}
              docs={openDocs}
              autoFill={allocAuto}
              onChanged={reloadDocs}
              onClose={() => setAllocFor('')}
            />
          )}
        </div>

        <section className="card list-card" ref={listRef}>
          <div className="list-head">
            <h2>{t('ar.invoiceList')}</h2>
            <ListFilter value={q} onChange={setQ} shown={shownInvoices.length + shownReceipts.length} total={invoices.length + receipts.length} />
          </div>
          <table className="report">
            <thead>
              <tr><th>{t('inv.no')}</th><th>{t('party.customer')}</th><th>{t('doc.date')}</th><th>{t('ar.due')}</th><th>{t('doc.status')}</th><th className="num">{t('ar.total')}</th><th className="num">{t('doc.paid')}</th><th className="num">{t('doc.owing')}</th></tr>
            </thead>
            <tbody>
              {shownInvoices.length === 0 && <tr><td colSpan={8} className="muted">{t(q ? 'search.noMatch' : 'ar.noInvoices')}</td></tr>}
              {shownInvoices.map((i) => (
                <tr key={i.id}>
                  <td>{i.invoice_no}</td>
                  <td>{i.contact_name || '—'}</td>
                  <td>{i.issue_date}</td>
                  <td>{i.due_date || '—'}</td>
                  <td><DocStatusBadge status={i.status} /></td>
                  <td className="num">{fmtUnits(toUnits(i.total))}</td>
                  <td className="num">{fmtUnits(toUnits(i.amount_paid))}</td>
                  <td className="num">{fmtUnits(toUnits(i.balance))}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <h3 className="list-sub">{t('ar.receipts')}</h3>
          <table className="report">
            <thead>
              <tr><th>{t('ar.receipt')}</th><th>{t('party.customer')}</th><th>{t('ar.receiptDate')}</th><th>{t('doc.status')}</th><th className="num">{t('doc.amount')}</th><th className="num">{t('alloc.allocated')}</th><th className="num">{t('alloc.unallocated')}</th><th /></tr>
            </thead>
            <tbody>
              {shownReceipts.length === 0 && <tr><td colSpan={8} className="muted">{t(q ? 'search.noMatch' : 'ar.noReceipts')}</td></tr>}
              {shownReceipts.map((r) => (
                <tr key={r.id} className={r.id === allocFor ? 'row-active' : ''}>
                  <td>{r.payment_no}</td>
                  <td>{r.contact_name || '—'}</td>
                  <td>{r.payment_date}</td>
                  <td><AllocStatusBadge status={r.status} amount={r.amount} unallocated={r.unallocated} /></td>
                  <td className="num">{fmtUnits(toUnits(r.amount))}</td>
                  <td className="num">{fmtUnits(toUnits(r.allocated))}</td>
                  <td className="num">{fmtUnits(toUnits(r.unallocated))}</td>
                  <td className="num">
                    {r.status === 'posted' && (
                      <button className="link" onClick={() => openAlloc(r.id, false)}>{t('alloc.title')}</button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </main>
    </div>
  );
}

