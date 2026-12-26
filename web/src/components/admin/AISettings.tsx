import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Pencil, Plus, Trash2, Zap } from 'lucide-react';
import { friendlyError } from '../../lib/api';
import {
  aiConfig, aiName, aiUsageOfAll, chooseAIModels, deleteAIModel, deleteAIProvider, offeredModels, saveAIModel, saveAIProvider,
  testAIModel, tokens, usd, type AIChoice, type AICompanyUsage, type AIConfig, type AIModel, type AIProvider,
} from '../../lib/ai';
import { useLang } from '../../lib/i18n';
import { confirm } from '../../ui';

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

// Addresses of well-known services in the OpenAI format; any other works too.
const KNOWN: [string, string][] = [
  ['OpenAI', 'https://api.openai.com/v1'],
  ['DeepSeek', 'https://api.deepseek.com/v1'],
  ['Google Gemini', 'https://generativelanguage.googleapis.com/v1beta/openai'],
  ['OpenRouter', 'https://openrouter.ai/api/v1'],
  ['Qwen', 'https://dashscope.aliyuncs.com/compatible-mode/v1'],
];

function ProviderForm({ p, busy, canStore, onSave, onClose }: {
  p?: AIProvider;
  busy: boolean;
  canStore: boolean;
  onSave: (v: { name: string; base_url: string; key?: string }) => void;
  onClose: () => void;
}) {
  const { t } = useLang();
  const [name, setName] = useState(p?.name ?? '');
  const [url, setURL] = useState(p?.base_url ?? '');
  const [key, setKey] = useState('');
  function submit(e: FormEvent) {
    e.preventDefault();
    onSave({ name, base_url: url, ...(key.trim() ? { key } : {}) });
  }
  return (
    <form className="ai-form" onSubmit={submit} autoComplete="off">
      <label>{t('ai.name')}<input value={name} maxLength={60} required autoFocus onChange={(e) => {
        setName(e.target.value);
        const known = KNOWN.find(([n]) => n.toLowerCase() === e.target.value.trim().toLowerCase());
        if (known && !url) setURL(known[1]);
      }} list="ai-names" placeholder="OpenAI" /></label>
      <label className="wide">{t('ai.address')}<input value={url} required onChange={(e) => setURL(e.target.value)} list="ai-urls" placeholder="https://api.example.com/v1" /></label>
      <label>{t('ai.key')}<input type="password" value={key} autoComplete="new-password" disabled={!canStore} onChange={(e) => setKey(e.target.value)}
        placeholder={p?.has_key ? t('ai.keepKey') : ''} /></label>
      <datalist id="ai-names">{KNOWN.map(([n]) => <option key={n} value={n} />)}</datalist>
      <datalist id="ai-urls">{KNOWN.map(([n, u]) => <option key={u} value={u}>{n}</option>)}</datalist>
      <button type="submit" className="primary" disabled={busy}>{t('ai.save')}</button>
      <button type="button" className="ghost" onClick={onClose}>{t('ai.cancel')}</button>
    </form>
  );
}

const price = (s: string) => (s.trim() === '' ? null : Number(s));

function ModelForm({ provider, m, busy, onSave, onClose }: {
  provider: AIProvider;
  m?: AIModel;
  busy: boolean;
  onSave: (v: { provider_id: string; name: string; price_in: number | null; price_out: number | null }) => void;
  onClose: () => void;
}) {
  const { t } = useLang();
  const [name, setName] = useState(m?.name ?? '');
  const [priceIn, setPriceIn] = useState(m?.price_in?.toString() ?? '');
  const [priceOut, setPriceOut] = useState(m?.price_out?.toString() ?? '');
  const [offered, setOffered] = useState<string[]>([]);
  const [note, setNote] = useState('');
  // The names to choose from; without them one can still be typed.
  useEffect(() => {
    if (m) return;
    offeredModels(provider.id).then((l) => {
      setOffered(l);
      setNote(t('ai.offered').replace('{n}', String(l.length)));
    }).catch((e) => setNote(`${t('ai.notOffered')} ${message(e)}`));
    /* eslint-disable-next-line react-hooks/exhaustive-deps */
  }, [provider.id]);
  function submit(e: FormEvent) {
    e.preventDefault();
    onSave({ provider_id: provider.id, name, price_in: price(priceIn), price_out: price(priceOut) });
  }
  return (
    <form className="ai-form" onSubmit={submit} autoComplete="off">
      <label className="wide">{t('ai.model')}<input value={name} disabled={!!m} required autoFocus={!m} list="ai-models" onChange={(e) => setName(e.target.value)} /></label>
      <label>{t('ai.priceIn')}<input className="num" type="number" min="0" step="any" value={priceIn} onChange={(e) => setPriceIn(e.target.value)} /></label>
      <label>{t('ai.priceOut')}<input className="num" type="number" min="0" step="any" value={priceOut} onChange={(e) => setPriceOut(e.target.value)} /></label>
      <datalist id="ai-models">{offered.map((n) => <option key={n} value={n} />)}</datalist>
      <button type="submit" className="primary" disabled={busy}>{t('ai.save')}</button>
      <button type="button" className="ghost" onClick={onClose}>{t('ai.cancel')}</button>
      {note && <p className="muted small">{note}</p>}
    </form>
  );
}

/** The models the server may use, which one serves what, and what it costs. */
export default function AISettings() {
  const { t } = useLang();
  const [c, setC] = useState<AIConfig | null>(null);
  const [usage, setUsage] = useState<AICompanyUsage[]>([]);
  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState('');
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  // What is being edited: "new", a provider's id, or "<provider>/new", "<provider>/<model>".
  const [open, setOpen] = useState('');

  useEffect(() => {
    aiConfig().then(setC).catch((e) => setError(message(e)));
    aiUsageOfAll().then(setUsage).catch((e) => setError(message(e)));
  }, []);

  async function act(fn: () => Promise<AIConfig>) {
    setError('');
    setOk('');
    setBusy(true);
    try {
      setC(await fn());
      setOpen('');
      setOk(t('ai.saved'));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  async function test(id: string) {
    setError('');
    setOk('');
    setBusy(true);
    setTesting(id || 'server');
    try {
      const r = await testAIModel(id);
      setC(await aiConfig());
      setOk(t(r.vision ? 'ai.testOk' : 'ai.testNoVision').replace('{m}', r.model).replace('{n}', tokens(r.millis)));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
      setTesting('');
    }
  }
  async function remove(name: string, fn: () => Promise<AIConfig>) {
    if (await confirm({ title: t('ai.deleteAsk').replace('{n}', name), body: t('ai.deleteBody'), confirmLabel: t('ai.delete'), danger: true })) act(fn);
  }
  const testButton = (id: string, name: string) => (
    <button type="button" className="ghost act" disabled={busy} aria-label={`${t('ai.test')} ${name}`} onClick={() => test(id)}>
      <Zap size={14} /> {t(testing === (id || 'server') ? 'ai.testing' : 'ai.test')}
    </button>
  );

  const all = (c?.providers ?? []).flatMap((p) => p.models.map((m) => ({ ...m, label: `${m.name} · ${p.name}` })));
  const byID = (id: string) => all.find((m) => m.id === id);
  function choice(p: AIChoice, field: 'model_id' | 'backup_id', empty: string) {
    return (
      <select value={p[field]} disabled={busy} aria-label={`${t(field === 'model_id' ? 'ai.model' : 'ai.backup')}: ${p.purpose === 'default' ? t('ai.default') : aiName(t, 'purpose', p.purpose)}`}
        onChange={(e) => act(() => chooseAIModels([{ purpose: p.purpose, model_id: p.model_id, backup_id: p.backup_id, [field]: e.target.value }]))}>
        <option value="">{empty}</option>
        {all.map((m) => <option key={m.id} value={m.id}>{m.label}</option>)}
      </select>
    );
  }
  const standard = c?.purposes.find((p) => p.purpose === 'default');
  const blind = (p: AIChoice) => p.pictures && byID(p.model_id || standard?.model_id || '')?.vision === false;

  return (
    <div className="ai-admin">
      {error && <div className="error" role="alert">{error}</div>}
      {ok && <div className="ok">{ok}</div>}
      <section className="card list-card">
        <div className="ops-head">
          <h2>{t('ai.providers')}</h2>
          <div className="grow" />
          <button type="button" className="primary act" disabled={busy || !c} onClick={() => setOpen('new')}><Plus size={14} /> {t('ai.addProvider')}</button>
        </div>
        <p className="muted small">{t('ai.providersHint')}</p>
        {c && !c.can_store && <div className="error">{friendlyError({ code: 'ai.no_cipher' })}</div>}
        {open === 'new' && c && <ProviderForm busy={busy} canStore={c.can_store} onClose={() => setOpen('')} onSave={(v) => act(() => saveAIProvider('', v))} />}
        {c?.server && (
          <p className="ai-server">
            {t(standard?.model_id ? 'ai.serverUnused' : 'ai.serverUsed').replace('{m}', `${c.server.model} (${c.server.host})`)} {testButton('', c.server.model)}
          </p>
        )}
        {c && c.providers.length === 0 && open !== 'new' && <p className="muted">{t('ai.empty')}</p>}
        {c?.providers.map((p) => (
          <div key={p.id} className="ai-provider">
            {open === p.id ? <ProviderForm p={p} busy={busy} canStore={c.can_store} onClose={() => setOpen('')} onSave={(v) => act(() => saveAIProvider(p.id, v))} /> : (
              <div className="ai-provider-head">
                <b>{p.name}</b>
                <span className="muted">{p.base_url}</span>
                <span className={p.has_key ? 'badge-ok' : 'badge-warn'}>{p.has_key ? `${t('ai.key')} ••••${p.key_last4}` : t('ai.noKey')}</span>
                <div className="grow" />
                <button type="button" className="ghost act" disabled={busy} onClick={() => setOpen(`${p.id}/new`)}><Plus size={14} /> {t('ai.addModel')}</button>
                <button type="button" className="ghost" disabled={busy} title={t('ai.edit')} aria-label={`${t('ai.edit')} ${p.name}`} onClick={() => setOpen(p.id)}><Pencil size={14} /></button>
                <button type="button" className="ghost danger" disabled={busy} title={t('ai.delete')} aria-label={`${t('ai.delete')} ${p.name}`} onClick={() => remove(p.name, () => deleteAIProvider(p.id))}><Trash2 size={14} /></button>
              </div>
            )}
            {p.models.length > 0 && (
              <table className="report">
                <thead><tr><th>{t('ai.model')}</th><th>{t('ai.vision')}</th><th className="num">{t('ai.priceIn')}</th><th className="num">{t('ai.priceOut')}</th><th /></tr></thead>
                <tbody>
                  {p.models.map((m) => (open === `${p.id}/${m.id}` ? (
                    <tr key={m.id}><td colSpan={5}><ModelForm provider={p} m={m} busy={busy} onClose={() => setOpen('')} onSave={(v) => act(() => saveAIModel(m.id, v))} /></td></tr>
                  ) : (
                    <tr key={m.id}>
                      <td>{m.name}</td>
                      <td>{m.vision === null ? <span className="badge-muted">{t('ai.untested')}</span>
                        : <span className={m.vision ? 'badge-ok' : 'badge-warn'}>{t(m.vision ? 'ai.yes' : 'ai.no')}</span>}</td>
                      <td className="num">{m.price_in ?? '—'}</td>
                      <td className="num">{m.price_out ?? '—'}</td>
                      <td className="ops-actions">
                        {testButton(m.id, m.name)}
                        <button type="button" className="ghost" disabled={busy} title={t('ai.edit')} aria-label={`${t('ai.edit')} ${m.name}`} onClick={() => setOpen(`${p.id}/${m.id}`)}><Pencil size={14} /></button>
                        <button type="button" className="ghost danger" disabled={busy} title={t('ai.delete')} aria-label={`${t('ai.delete')} ${m.name}`} onClick={() => remove(m.name, () => deleteAIModel(m.id))}><Trash2 size={14} /></button>
                      </td>
                    </tr>
                  )))}
                </tbody>
              </table>
            )}
            {open === `${p.id}/new` && <ModelForm provider={p} busy={busy} onClose={() => setOpen('')} onSave={(v) => act(() => saveAIModel('', v))} />}
          </div>
        ))}
      </section>

      {c && (
        <section className="card list-card">
          <h2>{t('ai.assign')}</h2>
          <p className="muted small">{t('ai.assignHint')}</p>
          <table className="report ai-assign">
            <thead><tr><th>{t('ai.usedFor')}</th><th>{t('ai.model')}</th><th>{t('ai.backup')}</th></tr></thead>
            <tbody>
              {c.purposes.map((p) => {
                const own = p.purpose === 'default';
                return (
                  <tr key={p.purpose}>
                    <td>
                      {own ? <b>{t('ai.default')}</b> : <>{aiName(t, 'purpose', p.purpose)}<div className="muted small">{aiName(t, 'feature', p.feature)}{p.pictures && ` · ${t('ai.withPictures')}`}</div></>}
                      {blind(p) && <div className="ar-late small">{t('ai.blind')}</div>}
                    </td>
                    <td>{choice(p, 'model_id', own ? (c.server ? t('ai.ofServer') : t('ai.none')) : t('ai.asDefault'))}</td>
                    <td>{choice(p, 'backup_id', own ? t('ai.noBackup') : t('ai.asDefault'))}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      )}

      <section className="card list-card">
        <h2>{t('ai.byCompany')}</h2>
        <table className="report">
          <thead><tr><th>{t('ai.company')}</th><th>{t('ai.state')}</th><th className="num">{t('ai.used')}</th><th className="num">{t('ai.limit')}</th><th className="num">{t('ai.cost')}</th></tr></thead>
          <tbody>
            {usage.map((u) => (
              <tr key={u.company_id}>
                <td><Link to={`/c/${u.company_id}/ai`}>{u.name}</Link></td>
                <td><span className={u.enabled ? 'badge-ok' : 'badge-muted'}>{t(u.enabled ? 'ai.on' : 'ai.off')}</span></td>
                <td className="num">{tokens(u.used_tokens)}</td>
                <td className="num">{tokens(u.monthly_tokens)}</td>
                <td className="num">{usd(u.usage) || '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}
