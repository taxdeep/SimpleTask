import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, Ban, Copy, FileMinus } from 'lucide-react';
import { unallocate } from '../lib/api';
import {
  COLL, getDoc, getDocEntries, openDocs, useDocText, voidDoc, type Doc, type DocEntry, type DocKind, type DocRow, type Mod,
} from '../lib/docs';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { useCompany } from '../lib/useCompany';
import AllocationPanel, { type OpenDoc } from '../components/AllocationPanel';
import { AllocStatusBadge, DocStatusBadge } from '../components/StatusBadge';
import { confirm, Dialog, toast } from '../ui';

const amt = (s?: string) => fmtUnits(toUnits(s));
/** Quantities and prices: at least two decimals for a price, no padding. */
const price = (s: string) => fmtUnits(toUnits(s), toUnits(s) % 100n === 0n ? 2 : 4);
const qty = (s: string) => (s.includes('.') ? s.replace(/\.?0+$/, '') : s);

/** One posted invoice or bill, payment or credit: its content, what settled it, its journal entries. */
export default function DocDetailPage({ mod, kind }: { mod: Mod; kind: DocKind }) {
  const { companyID = '', docID = '' } = useParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const { company } = useCompany(companyID);
  const base = `/c/${companyID}/${mod}`;
  const docsBase = `${base}/${COLL[mod].docs}`;
  const [d, setD] = useState<Doc | null>(null);
  const [entries, setEntries] = useState<DocEntry[]>([]);
  const [open, setOpen] = useState<DocRow[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [voiding, setVoiding] = useState(false);
  const [reason, setReason] = useState('');
  const [voidError, setVoidError] = useState('');

  const load = useCallback(async () => {
    try {
      const [doc, gl] = await Promise.all([getDoc(companyID, mod, kind, docID), getDocEntries(companyID, mod, kind, docID)]);
      // A payment or credit can still be applied to these.
      const list = kind !== 'docs' && doc.status !== 'void' ? await openDocs(companyID, mod, doc.party_id) : [];
      setD(doc);
      setEntries(gl);
      setOpen(list);
      setError('');
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, mod, kind, docID]);
  useEffect(() => {
    setD(null);
    load();
  }, [load]);

  const no = d?.no ?? '';
  const one = m(`one.${kind}`);
  usePageTitle(no ? `${one} ${no}` : one, company?.Name);

  const choices = useMemo<OpenDoc[]>(() => open.map((i) => ({
    id: i.id, no: i.no, date: i.date, due: i.due_date, partyId: i.party_id,
    partyName: i.party_name, currency: i.currency, total: i.total, balance: i.left,
  })), [open]);

  async function doVoid() {
    if (!reason.trim()) {
      setVoidError(m('voidReasonNeeded'));
      return;
    }
    setBusy(true);
    setVoidError('');
    try {
      await voidDoc(companyID, mod, kind, docID, reason.trim());
      setVoiding(false);
      toast.success(m('voided').replace('{no}', no));
      await load();
    } catch (e) {
      setVoidError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function removeAllocation(id: string, body: string) {
    if (!(await confirm({ title: t('alloc.removeConfirm'), body, confirmLabel: t('alloc.remove'), danger: true }))) return;
    setBusy(true);
    try {
      await unallocate(companyID, mod, id);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  const inv = kind === 'docs';
  const isVoid = d?.status === 'void';
  const canPost = !!company && company.Role !== 'viewer';
  const act = !!d && canPost && !isVoid;
  const owing = toUnits(d?.left) > 0n;
  const late = inv && !!d && !isVoid && owing && !!d.due_date && d.due_date < todayStr()
    ? Math.round((Date.parse(todayStr()) - Date.parse(d.due_date)) / 86400000) : 0;
  const foreign = !!d && !!company && d.currency !== company.BaseCurrency;

  const facts: [string, string][] = !d ? [] : [
    [kind === 'payments' ? m('payDate') : t('doc.date'), d.date],
    ...(inv ? [[t('doc.due'), d.due_date || '—'] as [string, string]] : []),
    ...(kind === 'payments' ? [
      [m('cashAcct'), `${d.account_code} · ${d.account_name}`] as [string, string],
      ...(d.method ? [[m('method'), t(`ar.method.${d.method}` as TKey)] as [string, string]] : []),
    ] : []),
    ...(d.reference ? [[m(kind === 'payments' ? 'refNo' : inv ? 'reference' : 'creditRef'), d.reference] as [string, string]] : []),
  ];
  const figures: [string, string][] = !d ? [] : inv
    ? [[m('total'), amt(d.total)], [m('paid'), amt(d.used)], [t('doc.owing'), isVoid ? '—' : amt(d.left)]]
    : [[m('total'), amt(d.total)], [t('alloc.allocated'), amt(d.used)], [t('alloc.unallocated'), isVoid ? '—' : amt(d.left)]];

  return (
    <div className="page">
      <main className="content je-page ar-doc">
        <header className="page-head">
          <Link className="ghost back-link" to={`${base}${inv ? '' : `?tab=${COLL[mod][kind]}`}`}><ArrowLeft size={14} /> {m('back')}</Link>
          <div className="grow" />
          {act && <button className="ghost act" onClick={() => { setReason(''); setVoidError(''); setVoiding(true); }}><Ban size={14} /> {m('void')}</button>}
          {d && canPost && inv && <Link className="ghost act" to={`${docsBase}/new?copy=${d.id}`}><Copy size={14} /> {m('copy')}</Link>}
          {act && inv && <Link className="ghost act" to={`${base}/credits/new?from=${d.id}`}><FileMinus size={14} /> {m('giveCredit')}</Link>}
          {act && inv && owing && <Link className="btn-primary-link" to={`${base}/${COLL[mod].payments}/new?doc=${d.id}`}>{m('pay')}</Link>}
        </header>

        {error && <div className="error" role="alert">{error}</div>}
        {!d && !error && <p className="muted">{t('common.loading')}</p>}

        {d && (
          <section className="card je-sheet">
            <header className="je-title">
              <div>
                <h1>
                  {one} {no}{' '}
                  {inv ? <DocStatusBadge status={d.status} />
                    : <AllocStatusBadge status={d.status} amount={d.total} unallocated={d.left} />}
                  {late > 0 && <span className="ar-late small"> {m('daysLate').replace('{n}', String(late))}</span>}
                </h1>
                <p className="je-memo">
                  {d.party_id
                    ? <Link to={`${base}?${new URLSearchParams({ ...(inv ? {} : { tab: COLL[mod][kind] }), party: d.party_id })}`}>{d.party_name}</Link>
                    : <span className="muted">{m('noParty')}</span>}
                </p>
              </div>
              <dl className="je-facts">
                {facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
                {d.source_id && (
                  <div><dt>{m('source')}</dt><dd><Link to={`${docsBase}/${d.source_id}`}>{d.source_number}</Link></dd></div>
                )}
              </dl>
            </header>
            {isVoid && <p className="je-warn">{m('voidedBecause').replace('{r}', d.void_reason)}</p>}

            <dl className="ar-figures">
              {figures.map(([k, v], i) => <div key={k} className={i === 2 && late > 0 ? 'ar-late' : ''}><dt>{k}</dt><dd>{v} <small>{d.currency}</small></dd></div>)}
            </dl>

            {d.lines && (
              <>
                <table className="stmt">
                  <thead>
                    <tr>
                      <th>{m('lineAcct')}</th><th>{m('desc')}</th><th className="num">{t('doc.qty')}</th>
                      <th className="num">{t('doc.price')}</th><th>{t('doc.tax')}</th><th className="num">{t('doc.amount')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {d.lines.map((l) => (
                      <tr key={l.id}>
                        <td>{l.account_code} · {l.account_name}</td><td>{l.description}</td><td className="num">{qty(l.qty)}</td>
                        <td className="num">{price(l.unit_price)}</td><td>{l.tax_code_id || '—'}</td><td className="num">{amt(l.amount)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                <div className="doc-tax">
                  <div className="doc-tax-row"><span className="lbl">{t('doc.subtotal')}</span><span className="amt">{amt(d.subtotal)}</span></div>
                  {(d.tax_breakdown ?? []).map((x) => (
                    <div className="doc-tax-row" key={x.code}><span className="lbl">{x.code}{toUnits(x.recoverable) !== 0n && <span className="muted small"> · {t('doc.recoverable')} {amt(x.recoverable)}</span>}</span><span className="amt">{amt(x.amount)}</span></div>
                  ))}
                  <div className="doc-tax-row total"><span className="lbl">{t('doc.total')}</span><b className="amt">{amt(d.total)} {d.currency}</b></div>
                </div>
              </>
            )}
            {d.memo && <p className="ar-memo"><span className="muted">{m('memo')}: </span>{d.memo}</p>}
            {d.created_by_name && <p className="muted small">{m('createdBy').replace('{who}', d.created_by_name)}</p>}
          </section>
        )}

        {d && !isVoid && (inv || !canPost) && (
          <section className="card ar-block">
            <h3>{m(inv ? 'settledBy' : 'appliedTo')}</h3>
            <table className="report journal">
              <thead>
                <tr>
                  {inv && <th>{m('type')}</th>}
                  <th>{m(inv ? 'docNo' : 'no.docs')}</th><th>{t('doc.date')}</th><th className="num">{t('alloc.amount')}</th>{inv && act && <th />}
                </tr>
              </thead>
              <tbody>
                {d.allocations.length === 0 && <tr><td colSpan={5} className="muted">{inv ? m('nothingYet') : t('alloc.none')}</td></tr>}
                {d.allocations.map((a) => {
                  const by: DocKind = a.kind.endsWith('credit') ? 'credits' : 'payments';
                  return (
                    <tr key={a.id}>
                      {inv && <td>{m(`one.${by}`)}</td>}
                      <td>{inv ? <Link to={`${base}/${COLL[mod][by]}/${a.payment_id}`}>{a.payment_no}</Link> : <Link to={`${docsBase}/${a.doc_id}`}>{a.doc_no}</Link>}</td>
                      <td>{inv ? a.created_at.slice(0, 10) : a.doc_date}</td>
                      <td className="num">{amt(a.amount)}</td>
                      {inv && act && (
                        <td className="num"><button className="link" disabled={busy} onClick={() => removeAllocation(a.id, `${a.payment_no} · ${amt(a.amount)}`)}>{t('alloc.remove')}</button></td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </section>
        )}

        {act && !inv && (
          <AllocationPanel
            companyID={companyID}
            mod={mod}
            credit={kind === 'credits'}
            payment={{
              id: d.id, no, partyId: d.party_id, partyName: d.party_name, currency: d.currency,
              amount: d.total, unallocated: d.left,
            }}
            docs={choices}
            docPath={(id) => `${docsBase}/${id}`}
            onChanged={load}
          />
        )}

        {entries.length > 0 && d && (
          <section className="card ar-block">
            <h3>{m('entries')}{foreign && <span className="muted small"> ({company?.BaseCurrency})</span>}</h3>
            {entries.map((e) => (
              <div key={e.entry_id} className="ar-entry">
                <p>
                  {t(`ar.entry.${e.kind}` as TKey)} · <Link to={`/c/${companyID}/entries/${e.entry_id}`}>{entryNo(e)}</Link>
                  <span className="muted"> · {e.date}</span>
                </p>
                <table className="report">
                  <thead><tr><th>{t('ledger.account')}</th><th className="num">{t('ledger.debit')}</th><th className="num">{t('ledger.credit')}</th></tr></thead>
                  <tbody>
                    {e.lines.map((l, i) => (
                      <tr key={i}>
                        <td>{l.account_code} · {l.account_name}</td>
                        <td className="num">{toUnits(l.base_debit) ? amt(l.base_debit) : ''}</td>
                        <td className="num">{toUnits(l.base_credit) ? amt(l.base_credit) : ''}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ))}
          </section>
        )}

        <Dialog open={voiding} title={m('voidTitle').replace('{no}', no)} size="sm" busy={busy} error={voidError || undefined}
          onClose={() => !busy && setVoiding(false)}
          primary={{ label: m('void'), onClick: doVoid, loading: busy, variant: 'danger' }}>
          <p>{m('voidBody')}</p>
          <label>{m('voidReason')}
            <input value={reason} onChange={(e) => setReason(e.target.value)} autoComplete="off" />
          </label>
        </Dialog>
      </main>
    </div>
  );
}
