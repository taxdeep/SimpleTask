import { useCallback, useEffect, useRef, useState, type DragEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { FileText, Store, Trash2, UploadCloud } from 'lucide-react';
import { friendlyError, listBankAccounts } from '../lib/api';
import { useLatest } from '../lib/latest';
import LoadProblem from '../components/LoadProblem';
import { useNeeded } from '../lib/needed';
import { useLang, type TKey } from '../lib/i18n';
import {
  discardIntake, intakeOverview, isReading, listIntake, retryIntake, uploadIntake,
  type DocKind, type DocStatus, type IntakeDoc, type IntakeOverview, type LineStatus,
} from '../lib/intake';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import type { BankAccount } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { useRefreshOnFocus } from '../lib/refresh';
import { Badge, type BadgeTone, confirm, MessageBar, Segmented } from '../ui';
import { getItem, setItem } from '../lib/storage';

const ACCEPT: Record<DocKind, string> = {
  statement: '.pdf,.jpg,.jpeg,.png,.webp,.csv,.txt,.ofx,.qfx,.qbo', bill: '.pdf,.jpg,.jpeg,.png,.webp',
};
const KIND_KEY = 'citus.intake.kind';
const BADGE: Record<DocStatus, BadgeTone> = {
  queued: 'neutral', reading: 'neutral', mapping: 'warning', review: 'info', done: 'success', failed: 'error',
};
const COUNTS: LineStatus[] = ['pending', 'posted', 'existing', 'duplicate', 'skipped'];
const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** Smart entry: statements and vendor bills are uploaded here, then reviewed one by one. */
export default function IntakePage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  usePageTitle(t('intake.title'));
  const canEdit = !!company?.Role && company.Role !== 'viewer';

  const [s, setS] = useState<IntakeOverview | null>(null);
  const [docs, setDocs] = useState<IntakeDoc[] | null>(null);
  const bankList = useNeeded(async () => ((await listBankAccounts(companyID)) ?? []).filter((b) => b.is_active), [] as BankAccount[], [companyID]);
  const { data: banks } = bankList;
  const [kind, setKind] = useState<DocKind>(() => (getItem(KIND_KEY) === 'bill' ? 'bill' : 'statement'));
  const [account, setAccount] = useState('');
  const [errors, setErrors] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [over, setOver] = useState(false);
  const picker = useRef<HTMLInputElement>(null);

  const latest = useLatest();
  const load = useCallback(() => {
    const live = latest();
    return listIntake(companyID).then((d) => { if (live()) setDocs(d ?? []); }).catch((e) => { if (live()) setErrors([message(e)]); });
  }, [companyID, latest]);
  useEffect(() => {
    setDocs(null);
    setErrors([]);
    intakeOverview(companyID).then(setS).catch((e) => setErrors([message(e)]));
    load();
  }, [companyID, load]);

  // While something is being read, look again every two seconds.
  const reading = (docs ?? []).some((d) => isReading(d.status));
  useEffect(() => {
    if (!reading) return;
    const id = setInterval(load, 2000);
    return () => clearInterval(id);
  }, [reading, load]);

  useRefreshOnFocus(() => {
    if (uploading) return;
    const live = latest();
    listIntake(companyID).then((d) => { if (live()) setDocs(d ?? []); }).catch(() => {});
  });

  async function upload(files: File[]) {
    if (files.length === 0 || uploading) return;
    setUploading(true);
    setErrors([]);
    const failed: string[] = [];
    let last = '';
    for (const f of files) {
      try {
        last = (await uploadIntake(companyID, kind, f, kind === 'bill' ? '' : account)).id;
      } catch (e) {
        failed.push(files.length > 1 ? `${f.name}: ${message(e)}` : message(e));
      }
    }
    setUploading(false);
    setErrors(failed);
    if (files.length === 1 && last) navigate(`/c/${companyID}/intake/${last}`);
    else load();
  }
  function drop(e: DragEvent) {
    e.preventDefault();
    setOver(false);
    upload([...e.dataTransfer.files]);
  }
  async function act(fn: () => Promise<unknown>) {
    setErrors([]);
    try {
      await fn();
    } catch (e) {
      setErrors([message(e)]);
    }
    load();
  }

  const ready = !!s?.storage;
  const bill = kind === 'bill';
  const noAI = bill ? s?.bill : s?.read || s?.suggest;
  const accountName = (id: string) => banks.find((b) => b.id === id)?.name ?? '';

  return (
    <div className="page">
      <main className="content ik-page">
        <header className="page-head">
          <h1>{t('intake.title')}</h1>
          <div className="grow" />
          <Link to="merchants" className="act"><Store size={14} /> {t('merchant.title')}</Link>
        </header>
        <p className="muted ik-intro">{t('intake.intro')}</p>
        <LoadProblem of={[bankList]} optional />
        {errors.length > 0 && <MessageBar key={errors.join()} tone="error" onDismiss={() => setErrors([])}>{errors.map((e) => <div key={e}>{e}</div>)}</MessageBar>}
        {s && !s.storage && <MessageBar tone="warning">{t('intake.noStorage')}</MessageBar>}
        {noAI && (
          <MessageBar tone="info">
            {friendlyError({ code: noAI })}{t('intake.stop')}{t(bill ? 'intake.noBill' : s?.read ? 'intake.noRead' : 'intake.noSuggest')} <Link to={`/c/${companyID}/ai`}>{t('intake.toAI')}</Link>
          </MessageBar>
        )}
        {s && !(bill ? s.bill : s.read) && !s.pdf_tools && <MessageBar tone="warning">{t('intake.noPdf')}</MessageBar>}

        {ready && canEdit && (
          <section className="card ik-upload">
            <div className="ik-kind">
              <Segmented value={kind} ariaLabel={t('intake.kindOf')} options={(['statement', 'bill'] as const).map((k) => ({ value: k, label: t(`intake.kindOf.${k}`) }))}
                onChange={(k) => { setItem(KIND_KEY, k); setKind(k as DocKind); }} />
              <span className="muted small">{t(`intake.hint.${kind}`)}</span>
            </div>
            <button type="button" className={`ik-drop${over ? ' over' : ''}`} disabled={uploading}
              onClick={() => picker.current?.click()} onDrop={drop}
              onDragOver={(e) => { e.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)}>
              <UploadCloud size={16} strokeWidth={1.5} aria-hidden />
              <b>{t(uploading ? 'intake.uploading' : 'intake.drop')}</b>
              <span>{t(bill ? 'intake.formatsBill' : 'intake.formats')}</span>
            </button>
            <input ref={picker} type="file" multiple hidden accept={ACCEPT[kind]} aria-label={t('intake.drop')}
              onChange={(e) => { upload([...(e.target.files ?? [])]); e.target.value = ''; }} />
            {!bill && (
              <label>{t('intake.forAccount')}
                <select value={account} onChange={(e) => setAccount(e.target.value)}>
                  <option value="">{t('intake.autoAccount')}</option>
                  {banks.map((b) => <option key={b.id} value={b.id}>{b.name} · {b.currency}</option>)}
                </select>
              </label>
            )}
          </section>
        )}

        {docs && (ready || docs.length > 0) && (
          <section className="card list-card">
            <table className="report ik-docs">
              <thead>
                <tr>
                  <th>{t('intake.file')}</th><th>{t('intake.kindOf')}</th><th>{t('intake.whose')}</th><th>{t('intake.when')}</th>
                  <th>{t('intake.state')}</th><th>{t('intake.content')}</th><th>{t('intake.uploaded')}</th><th />
                </tr>
              </thead>
              <tbody>
                {docs.length === 0 && <tr><td colSpan={8} className="muted">{t('intake.empty')}</td></tr>}
                {docs.map((d) => (
                  <tr key={d.id}>
                    <td><Link to={d.id}><FileText size={14} aria-hidden /> {d.file_name}</Link></td>
                    <td className="nowrap">{t(`intake.kindOf.${d.kind}`)}</td>
                    <td>{d.kind === 'bill' ? d.brief?.vendor : accountName(d.account_id) || <span className="muted">{[d.bank_name, d.account_hint && `…${d.account_hint}`].filter(Boolean).join(' ')}</span>}</td>
                    <td className="nowrap">{d.brief ? d.brief.date : d.period_start && `${d.period_start} – ${d.period_end}`}</td>
                    <td>
                      <Badge tone={BADGE[d.status]}>{t(`intake.status.${d.status}`)}</Badge>
                      {d.status === 'failed' && <div className="small ar-late">{friendlyError({ code: d.error_code, message: d.error_detail }) || d.error_detail}</div>}
                    </td>
                    <td className="small">{d.brief && [
                      d.brief.number, d.brief.date && `${fmtUnits(toUnits(d.brief.total))} ${d.currency}`, d.brief.posted_no && t('intake.bill.postedAs').replace('{n}', d.brief.posted_no),
                    ].filter(Boolean).join(' · ')}{COUNTS.filter((k) => d.counts?.[k]).map((k) => t(`intake.n.${k}` as TKey).replace('{n}', String(d.counts[k]))).join(' · ')}</td>
                    <td className="nowrap muted small">{new Date(d.created_at).toLocaleString('sv-SE').slice(0, 16)}</td>
                    <td className="ops-actions">
                      {canEdit && d.status === 'failed' && (
                        <button type="button" className="ghost" onClick={() => act(() => retryIntake(companyID, d.id))}>{t('intake.retry')}</button>
                      )}
                      {canEdit && !d.counts?.posted && !d.brief?.posted_no && d.status !== 'reading' && (
                        <button type="button" className="ghost danger" title={t('intake.discard')} aria-label={`${t('intake.discard')} ${d.file_name}`} onClick={async () => {
                          if (await confirm({ title: t('intake.discardAsk').replace('{f}', d.file_name), body: t('intake.discardBody'), confirmLabel: t('intake.discard'), danger: true })) act(() => discardIntake(companyID, d.id));
                        }}><Trash2 size={14} /></button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        )}
      </main>
    </div>
  );
}
