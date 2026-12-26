import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Download, PanelLeft, RefreshCw, Trash2, Undo2 } from 'lucide-react';
import DocForm, { type DocStart } from '../components/DocForm';
import IntakeOriginal, { useHideOriginal } from '../components/IntakeOriginal';
import { friendlyError, RequestError } from '../lib/api';
import { COLL, type DocRequest } from '../lib/docs';
import { useLang, type TKey } from '../lib/i18n';
import {
  discardIntake, getIntake, intakeFileURL, isReading, isVisual, postIntakeBill, refreshIntake, retryIntake, undoIntakeBill,
  type IntakeBill, type IntakeReview,
} from '../lib/intake';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { useCompany } from '../lib/useCompany';
import { confirm, MessageBar, toast } from '../ui';

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));
/** What the server asks about once more before it posts. */
const ASKS: Record<string, string> = { 'intake.total_differs': 'total_differs', 'intake.duplicate': 'duplicate' };
const billPath = (credit: boolean, id: string) => `ap/${COLL.ap[credit ? 'credits' : 'docs']}/${id}`;

/** What the form starts with. */
function startOf({ read, draft }: IntakeBill): DocStart {
  const v = read.vendor;
  return {
    no: '', goOn: false, party_id: draft.vendor_id, currency: draft.currency, exchange_rate: '', date: draft.date, due_date: draft.due_date,
    reference: draft.vendor_ref, memo: draft.memo, lines: draft.lines, tax_overrides: draft.tax_overrides, printed: read.total,
    newParty: v.name ? {
      type: 'vendor', name: v.name, email: v.email, phone: v.phone, address: v.address, tax_reg_no: v.tax_number, currency: draft.currency, notes: '',
    } : null,
  };
}

/** The bill as printed: once it is posted, or for those who may not post. */
function Printed({ bill, currency }: { bill: IntakeBill; currency: string }) {
  const { t } = useLang();
  const b = bill.read;
  return (
    <>
      <div className="ik-head">
        <div className="ik-fact"><span>{t('party.vendor')}</span><b>{b.vendor.name}</b></div>
        <div className="ik-fact"><span>{t('intake.bill.number')}</span><b>{b.number || '—'}</b></div>
        <div className="ik-fact"><span>{t('doc.date')}</span><b>{b.date}</b></div>
        {b.due_date && <div className="ik-fact"><span>{t('doc.due')}</span><b>{b.due_date}</b></div>}
      </div>
      <table className="report ik-printed">
        <tbody>
          {b.lines.map((l, i) => <tr key={i}><td>{l.description}</td><td className="num">{fmtUnits(toUnits(l.amount))}</td></tr>)}
          {b.taxes.map((x, i) => <tr key={`t${i}`}><td className="muted">{x.type}</td><td className="num">{fmtUnits(toUnits(x.amount))}</td></tr>)}
          <tr className="total"><td><b>{t('doc.total')}</b></td><td className="num"><b>{fmtUnits(toUnits(b.total))} {currency}</b></td></tr>
        </tbody>
      </table>
    </>
  );
}

/** One uploaded vendor bill: the original beside the bill form it filled in, to check, approve and post. */
export default function IntakeBillPage({ onStatement }: {
  /** Reads the file as a statement instead. */
  onStatement: () => Promise<void>;
}) {
  const { companyID = '', docID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  const canEdit = !!company?.Role && company.Role !== 'viewer';
  const base = `/c/${companyID}`;

  const [r, setR] = useState<IntakeReview | null>(null);
  /** Counts the proposals shown: each starts the form afresh. */
  const [round, setRound] = useState(0);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [hide, setHide] = useHideOriginal();
  usePageTitle(r?.file_name, t('intake.title'));

  const show = useCallback((x: IntakeReview) => { setR(x); setRound((n) => n + 1); }, []);
  const status = r?.status;
  const reviewing = status === 'review' || status === 'done';
  // What was read is compared with the books as they are now, once it is
  // there; not later, when somebody is typing.
  useEffect(() => {
    let live = true;
    const load = async () => {
      const x = await getIntake(companyID, docID);
      if (!live) return;
      const open = canEdit && (x.status === 'review' || x.status === 'done');
      const now = open ? await refreshIntake(companyID, docID).catch(() => x) : x;
      if (live) show(now);
    };
    const go = () => load().catch((e) => live && setError(message(e)));
    if (!status) {
      go();
      return () => { live = false; };
    }
    if (!isReading(status)) return;
    const id = setInterval(go, 2000);
    return () => { live = false; clearInterval(id); };
  }, [companyID, docID, canEdit, status, show]);

  const bill = r?.bill;
  const start = useMemo(() => (bill ? startOf(bill) : undefined), [bill]);

  async function act(fn: () => Promise<IntakeReview>) {
    setBusy(true);
    setError('');
    try {
      show(await fn());
    } catch (e) {
      setError(message(e));
    }
    setBusy(false);
  }
  /** Posts what the form holds; what the server doubts is asked about first. */
  async function post(d: DocRequest): Promise<boolean> {
    const accept: string[] = [];
    for (;;) {
      try {
        const x = await postIntakeBill(companyID, docID, !!bill?.draft.credit, d, accept);
        toast.success(t('intake.bill.posted').replace('{n}', x.bill?.posted_no ?? ''));
        show(x);
        return true;
      } catch (e) {
        const ask = e instanceof RequestError ? ASKS[e.code] : undefined;
        if (!ask || accept.includes(ask)) throw e;
        if (!(await confirm({ title: t(`intake.bill.ask.${ask}` as TKey), body: t(`intake.bill.askBody.${ask}` as TKey), confirmLabel: t('ar.twiceGo') }))) return false;
        accept.push(ask);
      }
    }
  }
  async function undo() {
    if (!(await confirm({ title: t('intake.bill.undoAsk').replace('{n}', bill?.posted_no ?? ''), body: t('intake.bill.undoBody'), confirmLabel: t('intake.undoOne'), danger: true }))) return;
    act(() => undoIntakeBill(companyID, docID));
  }
  async function retry() {
    if (reviewing && !(await confirm({ title: t('intake.retryAsk'), body: t('intake.retryBody'), confirmLabel: t('intake.retry') }))) return;
    act(async () => { await retryIntake(companyID, docID); return getIntake(companyID, docID); });
  }
  async function discard() {
    if (!r || !(await confirm({ title: t('intake.discardAsk').replace('{f}', r.file_name), body: t('intake.discardBody'), confirmLabel: t('intake.discard'), danger: true }))) return;
    try {
      await discardIntake(companyID, docID);
      navigate(`${base}/intake`);
    } catch (e) {
      setError(message(e));
    }
  }

  const visual = !!r && isVisual(r);
  const posted = !!bill?.posted_id;
  const credit = !!bill?.draft.credit;
  const reasons = posted ? [] : bill?.reasons ?? [];
  const notBill = reasons.includes('not_a_bill');
  /** "1, 2" for the lines whose account comes from there. */
  const linesBy = (by: string) => (bill?.line_by ?? []).flatMap((x, i) => (x === by ? [i + 1] : [])).join(', ');
  const sources = (['history', 'vendor', 'ai'] as const).filter(linesBy).map((by) => t(`intake.bill.by.${by}`).replace('{n}', linesBy(by)));

  /** The name of a part of the bill; "amount of line 2" says which line. */
  function field(f: string) {
    const n = /^amount of line (\d+)$/.exec(f)?.[1];
    if (n) return t('intake.bill.field.amount').replace('{n}', n);
    const key = `intake.bill.field.${f}`;
    const s = t(key as TKey);
    return s === key ? f : s;
  }
  function reason(x: string) {
    if (!bill) return null;
    const text = t(`intake.bill.why.${x}` as TKey);
    if (x === 'duplicate' || x === 'maybe_duplicate') {
      return <>{text} {bill.similar.slice(0, 5).map((s) => (
        <Link key={s.id} to={`${base}/${billPath(credit, s.id)}`} className="ik-same">{s.number} · {s.date} · {fmtUnits(toUnits(s.total))}</Link>
      ))}</>;
    }
    const fields = { unsure: bill.read.unsure, unseen: bill.read.unseen }[x];
    return fields ? `${text}${fields.map(field).join(t('intake.bill.comma'))}`
      : text.replace('{n}', String(bill.read.pages_read)).replace('{m}', String(bill.read.pages));
  }

  return (
    <div className="page">
      <main className="content ik-review">
        <header className="page-head">
          <Link to={`${base}/intake`} className="back-link"><ArrowLeft size={16} /> {t('intake.title')}</Link>
          <h1>{r?.file_name}</h1>
          {bill && !notBill && <span className="badge-muted">{t(credit ? 'ap.one.credits' : 'ap.one.docs')}</span>}
          <div className="grow" />
          {visual && (
            <button type="button" className="act" aria-pressed={!hide} onClick={() => setHide(!hide)}>
              <PanelLeft size={14} /> {t(hide ? 'intake.showOriginal' : 'intake.hideOriginal')}
            </button>
          )}
          {r && <a className="act" href={intakeFileURL(companyID, docID, true)} title={t('intake.download')} aria-label={t('intake.download')}><Download size={14} /></a>}
          {canEdit && !posted && (reviewing || status === 'failed') && (
            <button type="button" className="act" disabled={busy} title={t('intake.retry')} aria-label={t('intake.retry')} onClick={retry}><RefreshCw size={14} /></button>
          )}
          {canEdit && r && !posted && status !== 'reading' && (
            <button type="button" className="act danger" disabled={busy} title={t('intake.discard')} aria-label={t('intake.discard')} onClick={discard}><Trash2 size={14} /></button>
          )}
          {canEdit && posted && <button type="button" className="act" disabled={busy} onClick={undo}><Undo2 size={14} /> {t('intake.undoOne')}</button>}
        </header>
        {error && <MessageBar key={error} tone="error" onDismiss={() => setError('')}>{error}</MessageBar>}
        {status && isReading(status) && <MessageBar tone="info"><span className="ik-reading">{t('intake.readingNow')}</span></MessageBar>}
        {r && r.error_code && !isReading(r.status) && (
          <MessageBar tone={r.status === 'failed' ? 'error' : 'warning'} dismissible={false}>
            {friendlyError({ code: r.error_code, message: r.error_detail }) || r.error_detail}
          </MessageBar>
        )}

        {r && (reviewing || visual) && (
          <div className={`ik-split${visual && !hide ? ' both' : ''}`}>
            {visual && !hide && <IntakeOriginal companyID={companyID} doc={r} />}
            <section className="ik-main">
              {reasons.length > 0 && (
                <MessageBar tone="warning" dismissible={false}>
                  {reasons.length === 1 ? reason(reasons[0]) : <ul className="ik-reasons">{reasons.map((x) => <li key={x}>{reason(x)}</li>)}</ul>}
                </MessageBar>
              )}
              {canEdit && (notBill || status === 'failed') && (
                <p><button type="button" className="link" disabled={busy} onClick={() => onStatement().catch((e) => setError(message(e)))}>{t('intake.asStatement')}</button></p>
              )}
              {reviewing && bill && posted && (
                <div className="card">
                  <p className="ik-done">
                    <span className="badge-ok">{t('intake.is.posted')}</span>
                    <Link to={`${base}/${billPath(bill.posted_kind === 'vcredit', bill.posted_id)}`}>{bill.posted_no}</Link>
                    <Link to={`${base}/entries/${bill.entry_id}`}>{t('intake.bill.entry')}</Link>
                  </p>
                  <Printed bill={bill} currency={r.currency} />
                </div>
              )}
              {reviewing && bill && !posted && !notBill && (canEdit && start
                ? (
                  <>
                    {sources.length > 0 && <p className="muted small ik-sources">{t('intake.bill.sources')}{sources.join(t('intake.bill.semi'))}</p>}
                    <div className="ar-form ik-form">
                      <DocForm key={round} mod="ap" kind={credit ? 'credits' : 'docs'} companyID={companyID} start={start} list={`${base}/intake`} onPost={post} />
                    </div>
                  </>
                )
                : <div className="card"><Printed bill={bill} currency={bill.draft.currency} /></div>)}
            </section>
          </div>
        )}
      </main>
    </div>
  );
}
