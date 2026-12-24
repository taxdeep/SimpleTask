import { useCallback, useEffect, useRef, useState, type DragEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { FileText, Settings, Trash2, UploadCloud } from 'lucide-react';
import { friendlyError, listBankAccounts } from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import {
  discardIntake, intakeSettings, isReading, listIntake, retryIntake, saveIntakeSettings, testIntake, uploadIntake,
  type DocStatus, type IntakeDoc, type IntakeOverview, type LineStatus,
} from '../lib/intake';
import { usePageTitle } from '../lib/pageTitle';
import type { BankAccount } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { confirm, MessageBar, toast } from '../ui';

const ACCEPT = '.pdf,.jpg,.jpeg,.png,.webp,.csv,.txt,.ofx,.qfx,.qbo';
const BADGE: Record<DocStatus, string> = {
  queued: 'badge-muted', reading: 'badge-muted', mapping: 'badge-warn', review: 'badge-info', done: 'badge-ok', failed: 'badge-bad',
};
const COUNTS: LineStatus[] = ['pending', 'posted', 'existing', 'duplicate', 'skipped'];
const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** What an admin agrees to when switching it on, and may change later. */
function SettingsCard({ companyID, s, onSaved, onClose }: {
  companyID: string;
  s: IntakeOverview;
  onSaved: (s: IntakeOverview) => void;
  onClose: () => void;
}) {
  const { t } = useLang();
  const [limit, setLimit] = useState(String(s.monthly_tokens));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [tested, setTested] = useState('');

  async function save(enabled: boolean) {
    setBusy(true);
    setError('');
    try {
      const n = Number(limit.replace(/[,\s]/g, ''));
      if (!Number.isSafeInteger(n) || n < 0) throw new Error(friendlyError({ code: 'intake.bad_limit' }));
      onSaved(await saveIntakeSettings(companyID, { enabled, monthly_tokens: n }));
      toast.success(t('intake.saved'));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  async function test() {
    setBusy(true);
    setError('');
    setTested('');
    try {
      const r = await testIntake(companyID);
      setTested(t(r.vision ? 'intake.testOk' : 'intake.testNoVision').replace('{m}', r.model).replace('{n}', String(r.millis)));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="card ik-settings">
      <h2>{t(s.enabled ? 'intake.settings' : 'intake.privacyTitle')}</h2>
      <ul>
        <li>{t('intake.privacy1')}</li>
        <li>{t('intake.privacy2')}</li>
        <li>{t('intake.privacy3')}</li>
      </ul>
      <dl>
        <div><dt>{t('intake.model')}</dt><dd>{s.ai ? s.model : t('intake.none')}</dd></div>
        <div>
          <dt>{t('intake.used')}</dt>
          <dd>{s.used_tokens.toLocaleString('en-US')} token{s.cost_usd > 0 && ` · ≈ US$${s.cost_usd.toFixed(2)}`}</dd>
        </div>
        <label>{t('intake.limit')}<input className="num" inputMode="numeric" value={limit} onChange={(e) => setLimit(e.target.value)} /></label>
      </dl>
      {error && <div className="error" role="alert">{error}</div>}
      {tested && <div className="ok">{tested}</div>}
      <div className="ik-buttons">
        {s.enabled ? (
          <>
            <button type="button" className="primary" disabled={busy} onClick={() => save(true)}>{t('intake.save')}</button>
            <label className="ik-check">
              <input type="checkbox" checked disabled={busy} onChange={() => save(false)} /> {t('intake.switch')}
            </label>
          </>
        ) : (
          <button type="button" className="primary" disabled={busy} onClick={() => save(true)}>{t('intake.enable')}</button>
        )}
        <div className="grow" />
        <button type="button" disabled={busy || !s.ai} onClick={test}>{t('intake.test')}</button>
        {s.enabled && <button type="button" className="ghost" onClick={onClose}>{t('intake.close')}</button>}
      </div>
    </section>
  );
}

/** Smart entry: bank and card statements are uploaded here, then reviewed one by one. */
export default function IntakePage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  usePageTitle(t('intake.title'));
  const admin = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');
  const canEdit = !!company?.Role && company.Role !== 'viewer';

  const [settings, setSettings] = useState<IntakeOverview | null>(null);
  const [showSettings, setShowSettings] = useState(false);
  const [docs, setDocs] = useState<IntakeDoc[] | null>(null);
  const [banks, setBanks] = useState<BankAccount[]>([]);
  const [account, setAccount] = useState('');
  const [errors, setErrors] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [over, setOver] = useState(false);
  const picker = useRef<HTMLInputElement>(null);

  const load = useCallback(() => listIntake(companyID).then((d) => setDocs(d ?? [])).catch((e) => setErrors([message(e)])), [companyID]);
  useEffect(() => {
    setDocs(null);
    setErrors([]);
    intakeSettings(companyID).then(setSettings).catch((e) => setErrors([message(e)]));
    listBankAccounts(companyID).then((l) => setBanks((l ?? []).filter((b) => b.is_active))).catch(() => {});
    load();
  }, [companyID, load]);

  // While something is being read, look again every two seconds.
  const reading = (docs ?? []).some((d) => isReading(d.status));
  useEffect(() => {
    if (!reading) return;
    const id = setInterval(load, 2000);
    return () => clearInterval(id);
  }, [reading, load]);

  async function upload(files: File[]) {
    if (files.length === 0 || uploading) return;
    setUploading(true);
    setErrors([]);
    const failed: string[] = [];
    let last = '';
    for (const f of files) {
      try {
        last = (await uploadIntake(companyID, f, account)).id;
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

  const s = settings;
  const ready = !!s?.enabled && s.storage;
  const accountName = (id: string) => banks.find((b) => b.id === id)?.name ?? '';

  return (
    <div className="page">
      <main className="content ik-page">
        <header className="page-head">
          <h1>{t('intake.title')}</h1>
          <div className="grow" />
          {admin && s?.enabled && !showSettings && (
            <button type="button" className="act" onClick={() => setShowSettings(true)}><Settings size={14} /> {t('intake.settings')}</button>
          )}
        </header>
        <p className="muted ik-intro">{t('intake.intro')}</p>
        {errors.length > 0 && <MessageBar key={errors.join()} tone="error" onDismiss={() => setErrors([])}>{errors.map((e) => <div key={e}>{e}</div>)}</MessageBar>}
        {s && !s.storage && <MessageBar tone="warning">{t('intake.noStorage')}</MessageBar>}
        {s?.enabled && !s.ai && <MessageBar tone="info">{t('intake.noModel')}</MessageBar>}
        {s?.enabled && s.ai && !s.pdf_tools && <MessageBar tone="warning">{t('intake.noPdf')}</MessageBar>}

        {s && admin && (!s.enabled || showSettings) && (
          <SettingsCard key={String(s.enabled)} companyID={companyID} s={s} onSaved={setSettings} onClose={() => setShowSettings(false)} />
        )}
        {s && company && !admin && !s.enabled && (
          <section className="card"><h2>{t('intake.offTitle')}</h2><p className="muted">{t('intake.offAsk')}</p></section>
        )}

        {ready && canEdit && (
          <section className="card ik-upload">
            <button type="button" className={`ik-drop${over ? ' over' : ''}`} disabled={uploading}
              onClick={() => picker.current?.click()} onDrop={drop}
              onDragOver={(e) => { e.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)}>
              <UploadCloud size={26} strokeWidth={1.5} aria-hidden />
              <b>{t(uploading ? 'intake.uploading' : 'intake.drop')}</b>
              <span>{t('intake.formats')}</span>
            </button>
            <input ref={picker} type="file" multiple hidden accept={ACCEPT} aria-label={t('intake.drop')}
              onChange={(e) => { upload([...(e.target.files ?? [])]); e.target.value = ''; }} />
            <label>{t('intake.forAccount')}
              <select value={account} onChange={(e) => setAccount(e.target.value)}>
                <option value="">{t('intake.autoAccount')}</option>
                {banks.map((b) => <option key={b.id} value={b.id}>{b.name} · {b.currency}</option>)}
              </select>
            </label>
          </section>
        )}

        {docs && (ready || docs.length > 0) && (
          <section className="card list-card">
            <table className="report ik-docs">
              <thead>
                <tr>
                  <th>{t('intake.file')}</th><th>{t('intake.forAccount')}</th><th>{t('intake.period')}</th>
                  <th>{t('intake.state')}</th><th>{t('intake.lines')}</th><th>{t('intake.uploaded')}</th><th />
                </tr>
              </thead>
              <tbody>
                {docs.length === 0 && <tr><td colSpan={7} className="muted">{t('intake.empty')}</td></tr>}
                {docs.map((d) => (
                  <tr key={d.id}>
                    <td><Link to={d.id}><FileText size={14} aria-hidden /> {d.file_name}</Link></td>
                    <td>{accountName(d.account_id) || <span className="muted">{[d.bank_name, d.account_hint && `…${d.account_hint}`].filter(Boolean).join(' ')}</span>}</td>
                    <td className="nowrap">{d.period_start && `${d.period_start} – ${d.period_end}`}</td>
                    <td>
                      <span className={BADGE[d.status]}>{t(`intake.status.${d.status}`)}</span>
                      {d.status === 'failed' && <div className="small ar-late">{friendlyError({ code: d.error_code, message: d.error_detail }) || d.error_detail}</div>}
                    </td>
                    <td className="small">{COUNTS.filter((k) => d.counts?.[k]).map((k) => t(`intake.n.${k}` as TKey).replace('{n}', String(d.counts[k]))).join(' · ')}</td>
                    <td className="nowrap muted small">{new Date(d.created_at).toLocaleString('sv-SE').slice(0, 16)}</td>
                    <td className="ops-actions">
                      {canEdit && s?.enabled && d.status === 'failed' && (
                        <button type="button" className="ghost" onClick={() => act(() => retryIntake(companyID, d.id))}>{t('intake.retry')}</button>
                      )}
                      {canEdit && !d.counts?.posted && d.status !== 'reading' && (
                        <button type="button" className="ghost" title={t('intake.discard')} aria-label={`${t('intake.discard')} ${d.file_name}`} onClick={async () => {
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
