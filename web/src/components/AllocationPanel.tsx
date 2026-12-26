import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { allocate, listAllocations, unallocate, type SettleModule } from '../lib/api';
import { useLang } from '../lib/i18n';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import type { Allocation } from '../lib/types';
import { confirm } from '../ui';

/** An invoice (AR) or bill (AP) that may be settled. */
export interface OpenDoc {
  id: string;
  no: string;
  date: string;
  due: string;
  partyId: string;
  partyName: string;
  currency: string;
  total: string;
  balance: string;
}

/** The receipt (AR) or payment (AP) being allocated. */
export interface PaymentRef {
  id: string;
  no: string;
  partyId: string;
  partyName: string;
  currency: string;
  amount: string;
  unallocated: string;
}

/**
 * Allocation (核销) of one receipt/payment against open invoices/bills.
 * Shows what is already allocated (each removable), and the documents it can
 * still settle — same customer/vendor and currency, with an open balance —
 * with an amount per document. The server re-checks every rule under row
 * locks; the checks here are only so the button explains itself.
 */
export default function AllocationPanel(props: {
  companyID: string;
  mod: SettleModule;
  payment: PaymentRef;
  docs: OpenDoc[];
  /** Fill this document first when auto-filling (e.g. the invoice just posted). */
  preferDocId?: string;
  /** Auto-fill as soon as the panel opens. */
  autoFill?: boolean;
  /** Called after any change, so the parent reloads its lists. */
  onChanged: () => void;
  /** Omit when the panel is a fixed part of the page. */
  onClose?: () => void;
  /** The allocating document is a credit note. */
  credit?: boolean;
  /** The page of an allocated document. */
  docPath?: (id: string) => string;
}) {
  const { companyID, mod, payment, docs, preferDocId, onChanged, onClose, credit, docPath } = props;
  const { t } = useLang();
  const [existing, setExisting] = useState<Allocation[]>([]);
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');

  const partyLabel = t(mod === 'ar' ? 'party.customer' : 'party.vendor');
  const docLabel = t(mod === 'ar' ? 'inv.no' : 'ap.billNo');

  async function reload() {
    try {
      setExisting(await listAllocations(companyID, mod, credit ? { credit_id: payment.id } : { payment_id: payment.id }));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    setAmounts({});
    setError('');
    setOk('');
    reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, mod, payment.id]);

  // Documents this payment may settle, oldest due first (the preferred one on top).
  const candidates = useMemo(() => {
    const list = docs.filter((d) =>
      d.currency === payment.currency &&
      toUnits(d.balance) > 0n &&
      (!payment.partyId || !d.partyId || d.partyId === payment.partyId));
    const key = (d: OpenDoc) => d.due || d.date;
    list.sort((a, b) =>
      (b.id === preferDocId ? 1 : 0) - (a.id === preferDocId ? 1 : 0) ||
      key(a).localeCompare(key(b)) || a.no.localeCompare(b.no));
    return list;
  }, [docs, payment.currency, payment.partyId, preferDocId]);

  const unallocated = toUnits(payment.unallocated);
  const entered = candidates.reduce((s, d) => s + toUnits(amounts[d.id]), 0n);
  const left = unallocated - entered;
  const overDoc = (d: OpenDoc) => toUnits(amounts[d.id]) > toUnits(d.balance);
  const badInput = candidates.some((d) => toUnits(amounts[d.id]) < 0n || overDoc(d));
  const canSubmit = !busy && entered > 0n && left >= 0n && !badInput;

  /** Spread the unallocated amount over the candidates in order. */
  function fill() {
    let rest = unallocated;
    const next: Record<string, string> = {};
    for (const d of candidates) {
      if (rest <= 0n) break;
      const bal = toUnits(d.balance);
      const amt = bal < rest ? bal : rest;
      next[d.id] = plainUnits(amt);
      rest -= amt;
    }
    setAmounts(next);
  }

  // Open with a suggestion when asked (right after recording a payment):
  // once per payment, as soon as its candidate documents are known.
  const autoFilled = useRef('');
  useEffect(() => {
    if (!props.autoFill || autoFilled.current === payment.id || candidates.length === 0) return;
    autoFilled.current = payment.id;
    if (unallocated > 0n) fill();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [payment.id, props.autoFill, candidates.length]);

  async function submit() {
    setBusy(true); setError(''); setOk('');
    try {
      const items = candidates
        .filter((d) => toUnits(amounts[d.id]) > 0n)
        .map((d) => ({ doc_id: d.id, amount: plainUnits(toUnits(amounts[d.id]), 4) }));
      setExisting(await allocate(companyID, mod, payment.id, items, !!credit, payment.unallocated));
      setAmounts({});
      setOk(`${t('alloc.done')} ${fmtUnits(entered)} ${payment.currency}`);
      onChanged();
    } catch (e) {
      // It may have been done, here or by someone else: show how things stand.
      setAmounts({});
      await reload();
      onChanged();
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function remove(a: Allocation) {
    if (!(await confirm({ title: t('alloc.removeConfirm'), body: `${a.doc_no} · ${fmtUnits(toUnits(a.amount))}`, confirmLabel: t('alloc.remove'), danger: true }))) return;
    setBusy(true); setError(''); setOk('');
    try {
      await unallocate(companyID, mod, a.id);
      await reload();
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="card alloc-panel">
      <header className="list-head">
        <h3>
          {t('alloc.title')} · {payment.no}
          <span className="muted"> · {payment.partyName || '—'} · {fmtUnits(toUnits(payment.amount))} {payment.currency}</span>
        </h3>
        {onClose && <button className="ghost" onClick={onClose}>{t('alloc.close')}</button>}
      </header>

      <div className="alloc-summary">
        <span>{t('alloc.allocated')} <b>{fmtUnits(toUnits(payment.amount) - unallocated)}</b></span>
        <span>{t('alloc.unallocated')} <b>{fmtUnits(unallocated)}</b></span>
      </div>

      <h4 className="list-sub">{t('alloc.existing')}</h4>
      <table className="report">
        <thead>
          <tr><th>{docLabel}</th><th>{t('doc.date')}</th><th className="num">{t('alloc.amount')}</th><th /></tr>
        </thead>
        <tbody>
          {existing.length === 0 && <tr><td colSpan={4} className="muted">{t('alloc.none')}</td></tr>}
          {existing.map((a) => (
            <tr key={a.id}>
              <td>{docPath ? <Link to={docPath(a.doc_id)}>{a.doc_no}</Link> : a.doc_no}</td>
              <td>{a.doc_date}</td>
              <td className="num">{fmtUnits(toUnits(a.amount))}</td>
              <td className="num"><button className="link danger" disabled={busy} onClick={() => remove(a)}>{t('alloc.remove')}</button></td>
            </tr>
          ))}
        </tbody>
      </table>

      <h4 className="list-sub">{t('alloc.openDocs')}</h4>
      {!payment.partyId && <p className="muted small">{t('alloc.noParty')}</p>}
      <table className="report">
        <thead>
          <tr>
            <th>{docLabel}</th><th>{partyLabel}</th><th>{t('doc.date')}</th><th>{t('doc.due')}</th>
            <th className="num">{t('doc.owing')}</th><th className="num">{t('alloc.thisTime')}</th>
          </tr>
        </thead>
        <tbody>
          {candidates.length === 0 && <tr><td colSpan={6} className="muted">{t('alloc.noOpen')}</td></tr>}
          {candidates.map((d) => (
            <tr key={d.id} className={d.id === preferDocId ? 'alloc-prefer' : ''}>
              <td>{docPath ? <Link to={docPath(d.id)}>{d.no}</Link> : d.no}</td>
              <td>{d.partyName || '—'}</td>
              <td>{d.date}</td>
              <td>{d.due || '—'}</td>
              <td className="num">{fmtUnits(toUnits(d.balance))}</td>
              <td className="num">
                <input
                  className={`num w-120 ${overDoc(d) ? 'invalid' : ''}`}
                  value={amounts[d.id] ?? ''}
                  placeholder="0.00"
                  inputMode="decimal"
                  title={overDoc(d) ? t('alloc.overBalance') : undefined}
                  onChange={(e) => setAmounts((m) => ({ ...m, [d.id]: e.target.value }))}
                  onDoubleClick={() => {
                    // Double-click: settle this document with what is left.
                    const room = left + toUnits(amounts[d.id]);
                    const bal = toUnits(d.balance);
                    if (room > 0n) setAmounts((m) => ({ ...m, [d.id]: plainUnits(bal < room ? bal : room) }));
                  }}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <div className="entry-actions">
        <button className="ghost" disabled={busy || unallocated <= 0n || candidates.length === 0} onClick={fill}>{t('alloc.auto')}</button>
        <button className="ghost" disabled={busy} onClick={() => setAmounts({})}>{t('alloc.clear')}</button>
        <span className="muted small">{t('alloc.dblHint')}</span>
        <div className="totals">
          <span className="lbl">{t('alloc.thisTime')}</span> <b>{fmtUnits(entered)}</b>
          <span className="lbl"> · {t('alloc.left')}</span>{' '}
          <b className={left < 0n ? 'neg' : ''}>{fmtUnits(left)}</b>
        </div>
        <button className="primary" disabled={!canSubmit} onClick={submit}>{t('alloc.confirm')}</button>
      </div>
      {left < 0n && <div className="error">{t('alloc.overTotal')}</div>}
      {error && <div className="error">{error}</div>}
      {ok && <div className="ok">{ok}</div>}
    </section>
  );
}
