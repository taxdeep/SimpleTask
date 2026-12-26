import { Fragment, useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { AI_RECORDS_PAGE, aiActions, aiChanges, aiName, type AIActionRecord, type AIActionStatus } from '../lib/ai';
import { friendlyError, listParties } from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import { Badge, type BadgeTone, MessageBar } from '../ui';

const BADGE: Record<AIActionStatus, BadgeTone> = {
  proposed: 'info', done: 'success', failed: 'error', closed: 'neutral', undone: 'warning',
};
/** Where what an action made is shown. */
const MADE: Record<string, string> = { bill: 'ap/bills', vcredit: 'ap/credits' };
const when = (s: string) => new Date(s).toLocaleString('sv-SE').slice(0, 16);

/** The record of what AI proposed or did in this company, and who decided on it. */
export default function AIRecords({ companyID }: { companyID: string }) {
  const { t } = useLang();
  const [list, setList] = useState<AIActionRecord[] | null>(null);
  const [more, setMore] = useState(false);
  const [open, setOpen] = useState('');
  const [error, setError] = useState('');
  /** Customers and vendors by id: a record keeps ids only. */
  const [names, setNames] = useState<Record<string, string>>({});
  const base = `/c/${companyID}`;

  const load = useCallback(async (before: number) => {
    try {
      const got = await aiActions(companyID, before);
      setList((l) => (before ? [...(l ?? []), ...got] : got));
      setMore(got.length === AI_RECORDS_PAGE);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [companyID]);
  useEffect(() => {
    setList(null);
    setOpen('');
    setError('');
    load(0);
    // Without the names the ids are shown.
    listParties(companyID, 'all').then((l) => setNames(Object.fromEntries((l ?? []).map((p) => [p.id, p.name])))).catch(() => {});
  }, [load, companyID]);

  function details(a: AIActionRecord) {
    const changes = a.approved === null ? [] : aiChanges(a.input, a.approved);
    return (
      <div className="ai-details">
        {a.asked_by && <div>{t('ai.rec.askedBy').replace('{u}', a.asked_by)}</div>}
        {a.decided_by && a.decided_at && <div>{t(`ai.rec.by.${a.status}` as TKey).replace('{u}', a.decided_by).replace('{t}', when(a.decided_at))}</div>}
        {a.error_text && <div className={a.error_code || a.status === 'failed' ? 'ar-late' : 'muted'}>{(a.error_code && friendlyError({ code: a.error_code })) || a.error_text}</div>}
        {a.approved !== null && (changes.length === 0 ? <div>{t('ai.rec.asProposed')}</div> : (
          <table className="report">
            <thead><tr><th>{t('ai.rec.field')}</th><th>{t('ai.rec.proposed')}</th><th>{t('ai.rec.approved')}</th></tr></thead>
            <tbody>{changes.map((c) => <tr key={c.path}><td><code>{c.path}</code></td><td>{names[c.from] ?? (c.from || '—')}</td><td>{names[c.to] ?? (c.to || '—')}</td></tr>)}</tbody>
          </table>
        ))}
        <details>
          <summary>{t('ai.rec.input')}</summary>
          <pre>{JSON.stringify(a.input, null, 2)}</pre>
        </details>
      </div>
    );
  }

  return (
    <section className="card">
      <h2>{t('ai.rec.title')}</h2>
      <p className="muted small">{t('ai.rec.hint')}</p>
      {error && <MessageBar tone="error" onDismiss={() => setError('')}>{error}</MessageBar>}
      {list && (
        <table className="report ai-records">
          <thead>
            <tr><th>{t('ai.rec.time')}</th><th>{t('ai.rec.action')}</th><th>{t('ai.model')}</th><th>{t('ai.state')}</th><th>{t('ai.rec.result')}</th><th /></tr>
          </thead>
          <tbody>
            {list.length === 0 && <tr><td colSpan={6} className="muted">{t('ai.rec.empty')}</td></tr>}
            {list.map((a) => (
              <Fragment key={a.id}>
                <tr>
                  <td className="nowrap muted">{when(a.created_at)}</td>
                  <td>{aiName(t, 'action', a.action)}<div className="small muted">{a.purpose.startsWith('intake.') && a.ref ? <Link to={`${base}/intake/${a.ref}`}>{a.summary}</Link> : a.summary}</div></td>
                  <td>{a.model}</td>
                  <td><Badge tone={BADGE[a.status]}>{t(`ai.rec.is.${a.status}`)}</Badge></td>
                  <td>{a.made_no && (MADE[a.made_kind] ? <Link to={`${base}/${MADE[a.made_kind]}/${a.made_id}`}>{a.made_no}</Link> : a.made_no)}</td>
                  <td className="ik-more">
                    <button type="button" className="ghost" aria-expanded={open === a.id} aria-label={`${t('ai.rec.details')} ${a.summary}`} title={t('ai.rec.details')}
                      onClick={() => setOpen(open === a.id ? '' : a.id)}>{open === a.id ? <ChevronDown size={16} /> : <ChevronRight size={16} />}</button>
                  </td>
                </tr>
                {open === a.id && <tr className="ik-open"><td colSpan={6}>{details(a)}</td></tr>}
              </Fragment>
            ))}
          </tbody>
        </table>
      )}
      {more && list && <button type="button" className="link" onClick={() => load(list[list.length - 1].seq)}>{t('ai.rec.more')}</button>}
    </section>
  );
}
