import { useEffect, useState } from 'react';
import { AlertTriangle } from 'lucide-react';
import { getServerStatus } from '../../lib/api';
import { useLang } from '../../lib/i18n';
import type { ServerStatus as Status, Usage } from '../../lib/types';
import { bytes, percent } from './format';

const EVERY = 5000;

/** How the machine, the database and the attachments are doing, kept current. */
export default function ServerStatus() {
  const { t } = useLang();
  const [s, setS] = useState<Status | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    let timer: number | undefined;
    async function load() {
      // A page nobody looks at asks nothing.
      if (!document.hidden) {
        try {
          const x = await getServerStatus();
          if (live) { setS(x); setError(''); }
        } catch (e) {
          if (live) setError(e instanceof Error ? e.message : String(e));
        }
      }
      if (live) timer = window.setTimeout(load, EVERY);
    }
    load();
    return () => { live = false; window.clearTimeout(timer); };
  }, []);

  const since = (from: number) => {
    const m = Math.max(0, Math.floor((Date.now() - from) / 60_000));
    const [d, h] = [Math.floor(m / 1440), Math.floor((m % 1440) / 60)];
    if (d) return t('ops.daysHours').replace('{d}', String(d)).replace('{h}', String(h));
    return t('ops.hoursMinutes').replace('{h}', String(h)).replace('{m}', String(m % 60));
  };
  if (!s) return <section className="card"><h2>{t('ops.title')}</h2>{error ? <div className="error">{error}</div> : <p className="muted">{t('common.loading')}</p>}</section>;

  const { host: h, database: d, attachments: a } = s;
  const used = (u: Usage) => `${bytes(u.used)} / ${bytes(u.total)}`;
  const connected = percent({ used: d.connections, total: d.max_connections });
  return (
    <section className="card">
      <div className="ops-head">
        <h2>{t('ops.title')}</h2>
        <span className="muted small">{h.name} · {h.os}{h.uptime > 0 && ` · ${t('ops.uptime').replace('{t}', since(Date.now() - h.uptime * 1000))}`}</span>
      </div>
      {error && <div className="error">{t('ops.stale')} {error}</div>}
      <div className="ops-tiles">
        <Tile label={t('ops.cpu')} pct={h.cpu} warn={90} value={h.cpu === null ? '—' : `${Math.round(h.cpu)}%`}
          notes={[t('ops.cores').replace('{n}', String(h.cores)), h.load ? `${t('ops.load')} ${h.load.join(' / ')}` : '']} />
        <Tile label={t('ops.memory')} pct={h.memory && percent(h.memory)} warn={90} value={h.memory ? `${Math.round(percent(h.memory))}%` : '—'}
          notes={[h.memory ? used(h.memory) : '', `Citus ${bytes(h.app_memory)}`, h.swap ? `${t('ops.swap')} ${used(h.swap)}` : '']} />
        <Tile label={t('ops.disk')} pct={h.disk && percent(h.disk)} warn={85} value={h.disk ? `${Math.round(percent(h.disk))}%` : '—'}
          notes={[h.disk ? used(h.disk) : '', h.disk ? t('ops.free').replace('{n}', bytes(h.disk.total - h.disk.used)) : '']} />
        <Tile label={t('ops.database')} value={bytes(d.size)} warnText={connected >= 80 ? t('ops.high') : ''}
          notes={[`PostgreSQL ${d.version.split(' ')[0]}`, t('ops.connections').replace('{a}', String(d.connections)).replace('{b}', String(d.max_connections)), t('ops.uptime').replace('{t}', since(Date.parse(d.started_at)))]} />
        <Tile label={t('ops.attachments')} value={a.files ? bytes(a.size) : '0'}
          notes={[a.files ? t('ops.files').replace('{n}', String(a.files)) : t('ops.noAttachments')]} />
      </div>
      <details className="ops-tables">
        <summary>{t('ops.tables')}</summary>
        <table className="report">
          <thead><tr><th>{t('ops.table')}</th><th className="num">{t('ops.size')}</th></tr></thead>
          <tbody>{d.tables.map((x) => <tr key={x.name}><td>{x.name}</td><td className="num">{bytes(x.size)}</td></tr>)}</tbody>
        </table>
      </details>
      <p className="muted small">{t('ops.hint').replace('{v}', s.version).replace('{t}', since(Date.parse(s.started_at)))}</p>
    </section>
  );
}

/** One figure with its details, and a bar when it is a share of something. */
function Tile({ label, value, notes, pct = null, warn = 100, warnText = '' }: { label: string; value: string; notes: string[]; pct?: number | null; warn?: number; warnText?: string }) {
  const { t } = useLang();
  const high = pct !== null && pct >= warn ? t('ops.high') : warnText;
  return (
    <div className="ops-tile">
      <span className="ops-label">{label}{high && <em><AlertTriangle size={14} aria-hidden /> {high}</em>}</span>
      <b>{value}</b>
      {pct !== null && (
        <div className={high ? 'ops-meter high' : 'ops-meter'} role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)}>
          <i style={{ width: `${Math.min(100, pct)}%` }} />
        </div>
      )}
      {notes.filter(Boolean).map((n) => <span key={n}>{n}</span>)}
    </div>
  );
}
