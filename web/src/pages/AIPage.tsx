import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import AIRecords from '../components/AIRecords';
import { friendlyError } from '../lib/api';
import { aiName, aiOverview, saveAISettings, tokens, usd, type AIModelName, type AIOverview, type AISettings } from '../lib/ai';
import { useLang } from '../lib/i18n';
import { usePageTitle } from '../lib/pageTitle';
import { useCompany } from '../lib/useCompany';
import { MessageBar, toast } from '../ui';

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** A company's AI: whether it is on, for what, how much, and where data goes. */
export default function AIPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company } = useCompany(companyID);
  usePageTitle(t('ai.title'));
  const admin = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');

  const [s, setS] = useState<AIOverview | null>(null);
  const [limit, setLimit] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  function show(o: AIOverview) {
    setS(o);
    setLimit(tokens(o.monthly_tokens));
  }
  useEffect(() => {
    let live = true;
    setS(null);
    setError('');
    aiOverview(companyID).then((o) => live && show(o)).catch((e) => live && setError(message(e)));
    return () => { live = false; };
  }, [companyID]);

  async function save(change: Partial<AISettings>) {
    if (!s) return;
    setBusy(true);
    setError('');
    try {
      const n = Number(limit.replace(/[,\s]/g, ''));
      if (!limit.trim() || !Number.isSafeInteger(n) || n < 0) throw new Error(friendlyError({ code: 'ai.bad_limit' }));
      show(await saveAISettings(companyID, { enabled: s.enabled, monthly_tokens: n, features_off: s.features_off, ...change }));
      toast.success(t('ai.saved'));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }

  const noModel = !!s && s.features.every((f) => f.purposes.every((p) => p.models.length === 0));
  const where = (m: AIModelName) => `${m.model} · ${m.provider || t('ai.ofServer')} (${m.host})`;
  const share = s && s.monthly_tokens > 0 ? Math.min(100, (s.used_tokens / s.monthly_tokens) * 100) : 100;

  return (
    <div className="page">
      <main className="content ai-page">
        <header className="page-head">
          <h1>{t('ai.title')}</h1>
          {s && <span className={s.enabled ? 'badge-ok' : 'badge-muted'}>{t(s.enabled ? 'ai.on' : 'ai.off')}</span>}
        </header>
        <p className="muted ai-intro">{t('ai.intro')}</p>
        {error && <MessageBar tone="error" onDismiss={() => setError('')}>{error}</MessageBar>}
        {noModel && (
          <MessageBar tone="info">
            {t('ai.noModel')}{company?.Role === 'sysadmin' && <> <Link to="/admin?tab=ai">{t('ai.toAdmin')}</Link></>}
          </MessageBar>
        )}

        {s && (
          <section className="card">
            <h2>{t(s.enabled ? 'ai.whatHappens' : 'ai.before')}</h2>
            <ul className="ai-terms">
              <li>{t('ai.privacy1')}</li>
              <li>{t('ai.privacy2')}</li>
              <li>{t('ai.privacy3')}</li>
              <li>{t('ai.privacy4')}</li>
            </ul>
            {admin && (
              <div className="ai-row">
                <label className="ai-limit">{t('ai.limit')}
                  <input className="num" inputMode="numeric" value={limit} onChange={(e) => setLimit(e.target.value)} />
                </label>
                {s.enabled ? (
                  <>
                    <button type="button" className="primary" disabled={busy} onClick={() => save({})}>{t('ai.save')}</button>
                    <div className="grow" />
                    <button type="button" disabled={busy} onClick={() => save({ enabled: false })}>{t('ai.disable')}</button>
                  </>
                ) : (
                  <button type="button" className="primary" disabled={busy} onClick={() => save({ enabled: true })}>{t('ai.enable')}</button>
                )}
              </div>
            )}
            {!admin && company && !s.enabled && <p className="muted">{t('ai.askAdmin')}</p>}
          </section>
        )}

        {s && (
          <section className="card">
            <h2>{t('ai.features')}</h2>
            <table className="report">
              <thead><tr><th>{t('ai.usedFor')}</th><th>{t('ai.sentTo')}</th><th>{t('ai.backup')}</th></tr></thead>
              {s.features.map((f) => (
                <tbody key={f.id}>
                  <tr className="ai-feature">
                    <td colSpan={3}>
                      <label className="ai-check">
                        <input type="checkbox" checked={!s.features_off.includes(f.id)} disabled={!admin || busy}
                          onChange={(e) => save({ features_off: e.target.checked ? s.features_off.filter((x) => x !== f.id) : [...s.features_off, f.id] })} />
                        {aiName(t, 'feature', f.id)}
                      </label>
                      <div className="muted small">{aiName(t, 'about', f.id)}</div>
                    </td>
                  </tr>
                  {f.purposes.map((p) => (
                    <tr key={p.id}>
                      <td className="ai-purpose">{aiName(t, 'purpose', p.id)}</td>
                      <td>{p.models[0] ? where(p.models[0]) : <span className="muted">{t('ai.none')}</span>}</td>
                      <td>{p.models[1] ? where(p.models[1]) : <span className="muted">—</span>}</td>
                    </tr>
                  ))}
                </tbody>
              ))}
            </table>
          </section>
        )}

        {s && (
          <section className="card">
            <h2>{t('ai.used')}</h2>
            <div className="ai-used">
              <b>{tokens(s.used_tokens)}</b> / {tokens(s.monthly_tokens)} token <span className="muted">{usd(s.usage)}</span>
            </div>
            <div className={`ops-meter${share >= 90 ? ' high' : ''}`}><i style={{ width: `${share}%` }} /></div>
            {s.usage.length > 0 && (
              <table className="report">
                <thead>
                  <tr>
                    <th>{t('ai.usedFor')}</th><th>{t('ai.model')}</th><th className="num">{t('ai.calls')}</th>
                    <th className="num">{t('ai.input')}</th><th className="num">{t('ai.output')}</th><th className="num">{t('ai.cost')}</th>
                  </tr>
                </thead>
                <tbody>
                  {s.usage.map((u) => (
                    <tr key={`${u.purpose}|${u.provider}|${u.model}`}>
                      <td>{aiName(t, 'purpose', u.purpose)}</td>
                      <td>{u.model}{u.provider && <span className="muted"> · {u.provider}</span>}</td>
                      <td className="num">{u.calls}{u.failed > 0 && <span className="ar-late"> ({t('ai.failed').replace('{n}', String(u.failed))})</span>}</td>
                      <td className="num">{tokens(u.input_tokens)}</td>
                      <td className="num">{tokens(u.output_tokens)}</td>
                      <td className="num">{usd([u]) || <span className="muted">{t('ai.noPrice')}</span>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>
        )}
        {s && <AIRecords companyID={companyID} />}
      </main>
    </div>
  );
}
