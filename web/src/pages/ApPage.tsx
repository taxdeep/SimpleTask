import { useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { listAPBills, listAPPayments, listParties, listTaxCodes, postAPBill, postAPPayment } from '../lib/api';
import { addMonths, todayStr } from '../lib/fiscalYear';
import { useFiscalYear } from '../lib/useFiscalYear';
import type { APLine, BillListItem, Party, PaymentListItem } from '../lib/types';
import type { TaxCode } from '../lib/api';
import { useLang } from '../lib/i18n';
import { partyOptions, taxOptions } from '../lib/partyLabel';
import { useCompanyCurrencies } from '../lib/currencies';
import { payFromAccounts, postableOptions, roleAccount, useChartAccounts } from '../lib/accounts';
import { rank } from '../lib/search';
import Combobox from '../components/Combobox';
import ListFilter, { useListFilter } from '../components/ListFilter';
import LineGrid, { fmtAmount, parseAmount } from '../components/LineGrid';
import DocTax, { lineAmount, type TaxOverrides } from '../components/DocTax';
import AllocationPanel, { type OpenDoc } from '../components/AllocationPanel';
import { AllocStatusBadge, DocStatusBadge } from '../components/StatusBadge';
import { fmtUnits, toUnits } from '../lib/money';

/** One editable AP bill line. */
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
  return { id: nextId++, account: '6000', description: '', qty: '1', unit_price: '', tax };
}

/** Excel-style AP entry screen (QuickBooks/Sage-like dense bill grid). */
export default function ApPage(_props: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { year } = useFiscalYear(companyID);
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const [bills, setBills] = useState<BillListItem[]>([]);
  const [payments, setPayments] = useState<PaymentListItem[]>([]);
  const [vendors, setVendors] = useState<Party[]>([]);
  const [vendorId, setVendorId] = useState('');
  // The document total with tax, from the tax preview.
  const [gross, setGross] = useState('0');
  // The vendor invoice's tax amounts, where they differ from the computed.
  const [overrides, setOverrides] = useState<TaxOverrides>({});

  const [billNo, setBillNo] = useState('');
  const [billDate, setBillDate] = useState(() => todayStr());
  const [dueDate, setDueDate] = useState(() => addMonths(todayStr(), 1));
  // The document currency: the base until another enabled one is picked.
  const [currencyPick, setCurrency] = useState('');
  const currency = currencyPick || cur.base;
  const [lines, setLines] = useState<DraftLine[]>([mkLine()]);
  const [lastBillID, setLastBillID] = useState('');
  const [payNo, setPayNo] = useState('');
  const [payVendorId, setPayVendorId] = useState('');
  const [payAmount, setPayAmount] = useState('');
  const [payDate, setPayDate] = useState(() => todayStr());
  // The account the money goes through; '' = the role default.
  const [payAccount, setPayAccount] = useState('');
  const [error, setError] = useState('');
  // A failed load shows in the page's error area instead of an empty list (A-22).
  const loadFailed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  const [okMsg, setOkMsg] = useState('');
  const [busy, setBusy] = useState(false);
  // Allocation panel: which payment, whether to pre-fill a suggestion.
  const [allocFor, setAllocFor] = useState('');
  const [allocAuto, setAllocAuto] = useState(false);
  const allocRef = useRef<HTMLDivElement>(null);

  const expenseOptions = useMemo(() => postableOptions(chart.accounts, { types: ['expense', 'asset'], currency, base: cur.base, bank: false }),
    [chart.accounts, currency, cur.base]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  const vendorsOpts = useMemo(() => partyOptions(vendors, t('party.bothMark')), [vendors, t]);
  // List filter (?q=), also how the global search lands on a document.
  const [q, setQ, listRef] = useListFilter<HTMLElement>();
  const shownBills = useMemo(() => rank(bills, q, (b) => [b.bill_no, b.vendor_name, b.bill_date, b.due_date, b.status, b.total]), [bills, q]);
  const shownPayments = useMemo(() => rank(payments, q, (p) => [p.payment_no, p.vendor_name, p.payment_date, p.status, p.amount]), [payments, q]);

  /** Reload bills and payments (balances change with every allocation). */
  function reloadDocs() {
    return Promise.all([
      listAPBills(companyID).then((x) => setBills(x ?? [])).catch(loadFailed),
      listAPPayments(companyID).then((x) => setPayments(x ?? [])).catch(loadFailed),
    ]);
  }

  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(loadFailed);
    listParties(companyID, 'vendor').then((x) => setVendors(x ?? [])).catch(loadFailed);
    reloadDocs();
    setAllocFor('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  const openDocs = useMemo<OpenDoc[]>(() => bills.map((b) => ({
    id: b.id, no: b.bill_no, date: b.bill_date, due: b.due_date, partyId: b.vendor_id,
    partyName: b.vendor_name, currency: b.currency, total: b.total, balance: b.balance,
  })), [bills]);
  const allocPayment = payments.find((p) => p.id === allocFor);
  // The bill just posted, if the payment being entered can be applied to it.
  const lastBill = bills.find((b) => b.id === lastBillID);
  const applyToLast = !!lastBill && toUnits(lastBill.balance) > 0n &&
    lastBill.currency === currency && (lastBill.vendor_id || '') === payVendorId;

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
  const defaultTax = vendors.find((p) => p.id === vendorId)?.default_tax_code ?? '';
  const taxLines = useMemo(() => lines.map((l) => ({ amount: lineAmount(l.qty, l.unit_price), tax_code: l.tax })), [lines]);

  /** Pick the party; untaxed lines take its default tax code. */
  function pickParty(id: string) {
    setVendorId(id);
    const tax = vendors.find((p) => p.id === id)?.default_tax_code;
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

  async function handleBill() {
    setError(''); setOkMsg('');
    if (!billNo) { setError(t('ap.billNoRequired')); return; }
    if (lines.some((l) => !l.account || !l.unit_price)) { setError(t('misc.lineRequired')); return; }
    setBusy(true);
    try {
      const res = await postAPBill(companyID, {
        bill_no: billNo,
        vendor_id: vendorId || undefined,
        currency,
        bill_date: billDate,
        due_date: dueDate,
        idempotency_key: `ap:bill:${billNo}`,
        lines: lines.map<APLine>((l) => ({
          account_code: l.account,
          description: l.description,
          qty: l.qty || '1',
          unit_price: l.unit_price || '0',
          tax_code_id: l.tax || undefined,
        })),
        tax_overrides: Object.entries(overrides).map(([code, amount]) => ({ code, amount })),
      });
      setOkMsg(t('ap.billPosted').replace('{no}', res.BillNo).replace('{total}', res.Total).replace('{gl}', res.GLEntryID.slice(0, 8)));
      setLastBillID(res.ID);
      setPayVendorId(vendorId);
      setPayAmount(res.Total);
      setPayNo(`PAY-${res.BillNo}`);
      setBillNo('');
      setLines([mkLine(defaultTax)]);
      setOverrides({});
      reloadDocs();
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handlePayment() {
    setError(''); setOkMsg('');
    if (!payNo || !payAmount) { setError(t('ap.payRequired')); return; }
    setBusy(true);
    try {
      const res = await postAPPayment(companyID, {
        payment_no: payNo,
        vendor_id: payVendorId || undefined,
        currency,
        payment_date: payDate,
        amount: payAmount,
        // Apply straight to the bill just posted (the server caps it at its
        // balance); anything left is offered in the allocation panel.
        bill_id: applyToLast ? lastBillID : undefined,
        account_code: (payAccount || roleAccount(chart.accounts, 'default_cash')) || undefined,
        idempotency_key: `ap:pay:${payNo}`,
      });
      const left = toUnits(res.Amount) - toUnits(res.Allocated);
      setOkMsg(`${t('ap.paymentPosted').replace('{no}', res.PaymentNo)} · ${fmtUnits(toUnits(res.Amount))} · ${t('alloc.allocated')} ${fmtUnits(toUnits(res.Allocated))}` +
        (left > 0n ? ` · ${t('alloc.leftAfter').replace('{amt}', fmtUnits(left))}` : ''));
      setPayNo(''); setPayAmount(''); setLastBillID('');
      await reloadDocs();
      if (left > 0n) openAlloc(res.ID, true);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('ap.payFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content ledger-grid">
        <section className="card entry-card" data-create="bill">
          <div className="entry-head">
            <div className="fld">
              <span>{t('ap.billNo')}</span>
              <input value={billNo} onChange={(e) => setBillNo(e.target.value)} placeholder="BILL-001" className="w-120" />
            </div>
            <div className="fld grow">
              <span>{t('party.vendor')}</span>
              <Combobox value={vendorId} onChange={pickParty} options={vendorsOpts} emptyLabel={t('party.select')} placeholder={t('search.typeParty')} noMatchText={t('search.noMatch')} />
            </div>
            <div className="fld">
              <span>{t('ap.billDate')}</span>
              <input type="date" value={billDate} onChange={(e) => setBillDate(e.target.value)} className="w-120" />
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
                title: t('ap.expenseAcct'),
                width: 220,
                get: (l) => l.account,
                render: (l) => (
                  <Combobox className="cell" arrowOpens={false} value={l.account} onChange={(v) => update(l.id, { account: v })} options={expenseOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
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
              if (col.title === t('ap.expenseAcct')) return `${t('doc.total')}:`;
              return null;
            }}
          />

          <DocTax companyID={companyID} date={billDate} currency={currency} lines={taxLines} overrides={overrides} onOverrides={setOverrides} onTotal={setGross} />

          <div className="entry-actions">
            <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
            <span className="muted small">{t('common.pasteHint')}</span>
            <div className="totals">
              <span className="lbl">{t('doc.grandTotal')}</span>
              <b>{fmtUnits(toUnits(gross))} {currency}</b>
            </div>
            <button className="primary" onClick={handleBill} disabled={busy}>
              {busy ? t('ledger.posting') : t('ap.postBill')}
            </button>
          </div>
        </section>

        <section className="card" data-create="payment">
          <h2>{t('ap.registerPayment')}</h2>
          <div className="form-row">
            <label>{t('ap.paymentNo')}<input value={payNo} onChange={(e) => setPayNo(e.target.value)} placeholder="PAY-001" /></label>
            <label className="grow">{t('party.vendor')}
              <Combobox value={payVendorId} onChange={setPayVendorId} options={vendorsOpts} emptyLabel={t('party.select')} placeholder={t('search.typeParty')} noMatchText={t('search.noMatch')} />
            </label>
            <label>{t('ap.paymentDate')}<input type="date" value={payDate} onChange={(e) => setPayDate(e.target.value)} /></label>
            <label>{t('doc.amount')}<input value={payAmount} onChange={(e) => setPayAmount(e.target.value)} placeholder="0.00" /></label>
            <label>{t('ap.payFrom')}
              <select value={payAccount || roleAccount(chart.accounts, 'default_cash')} onChange={(e) => setPayAccount(e.target.value)}>
                {payFromAccounts(chart.accounts, currency, cur.base).map((a) => (
                  <option key={a.code} value={a.code}>{a.code} · {a.name}{a.currency !== cur.base ? ` (${a.currency})` : ''}</option>
                ))}
              </select>
            </label>
          </div>
          {applyToLast && <p className="muted">{t('alloc.applyTo').replace('{doc}', lastBill!.bill_no)}</p>}
          <div className="form-row">
            <button className="primary" onClick={handlePayment} disabled={busy}>{t('ap.postPayment')}</button>
          </div>

          {error && <div className="error">{error}</div>}
          {okMsg && <div className="ok">{okMsg}</div>}
        </section>

        <div ref={allocRef}>
          {allocPayment && (
            <AllocationPanel
              companyID={companyID}
              mod="ap"
              payment={{
                id: allocPayment.id, no: allocPayment.payment_no, partyId: allocPayment.vendor_id,
                partyName: allocPayment.vendor_name, currency: allocPayment.currency,
                amount: allocPayment.amount, unallocated: allocPayment.unallocated,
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
            <h2>{t('ap.billList')}</h2>
            <ListFilter value={q} onChange={setQ} shown={shownBills.length + shownPayments.length} total={bills.length + payments.length} />
          </div>
          <table className="report">
            <thead>
              <tr><th>{t('ap.billNo')}</th><th>{t('party.vendor')}</th><th>{t('ap.billDate')}</th><th>{t('ap.due')}</th><th>{t('doc.status')}</th><th className="num">{t('ap.total')}</th><th className="num">{t('ap.paid')}</th><th className="num">{t('doc.owing')}</th></tr>
            </thead>
            <tbody>
              {shownBills.length === 0 && <tr><td colSpan={8} className="muted">{t(q ? 'search.noMatch' : 'ap.noBills')}</td></tr>}
              {shownBills.map((b) => (
                <tr key={b.id}>
                  <td>{b.bill_no}</td>
                  <td>{b.vendor_name || '—'}</td>
                  <td>{b.bill_date}</td>
                  <td>{b.due_date || '—'}</td>
                  <td><DocStatusBadge status={b.status} /></td>
                  <td className="num">{fmtUnits(toUnits(b.total))}</td>
                  <td className="num">{fmtUnits(toUnits(b.amount_paid))}</td>
                  <td className="num">{fmtUnits(toUnits(b.balance))}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <h3 className="list-sub">{t('ap.payments')}</h3>
          <table className="report">
            <thead>
              <tr><th>{t('ap.payment')}</th><th>{t('party.vendor')}</th><th>{t('ap.paymentDate')}</th><th>{t('doc.status')}</th><th className="num">{t('doc.amount')}</th><th className="num">{t('alloc.allocated')}</th><th className="num">{t('alloc.unallocated')}</th><th /></tr>
            </thead>
            <tbody>
              {shownPayments.length === 0 && <tr><td colSpan={8} className="muted">{t(q ? 'search.noMatch' : 'ap.noPayments')}</td></tr>}
              {shownPayments.map((p) => (
                <tr key={p.id} className={p.id === allocFor ? 'row-active' : ''}>
                  <td>{p.payment_no}</td>
                  <td>{p.vendor_name || '—'}</td>
                  <td>{p.payment_date}</td>
                  <td><AllocStatusBadge status={p.status} amount={p.amount} unallocated={p.unallocated} /></td>
                  <td className="num">{fmtUnits(toUnits(p.amount))}</td>
                  <td className="num">{fmtUnits(toUnits(p.allocated))}</td>
                  <td className="num">{fmtUnits(toUnits(p.unallocated))}</td>
                  <td className="num">
                    {p.status === 'posted' && (
                      <button className="link" onClick={() => openAlloc(p.id, false)}>{t('alloc.title')}</button>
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

