import { useEffect, useState } from 'react';
import { DatabaseBackup, Download, Trash2 } from 'lucide-react';
import { backupURL, createBackup, deleteBackup, listBackups } from '../../lib/api';
import { useLang, type TKey } from '../../lib/i18n';
import type { Backups as List } from '../../lib/types';
import { confirm } from '../../ui/confirm';
import { bytes } from './format';

/** Database backups: made every day and on request, to be kept elsewhere too. */
export default function Backups() {
  const { t } = useLang();
  const [b, setB] = useState<List | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');

  async function act(fn: () => Promise<List>, done: TKey | '' = '') {
    setError('');
    setOk('');
    setBusy(true);
    try {
      setB(await fn());
      if (done) setOk(t(done));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      // A failed attempt is on the list too.
      await listBackups().then(setB).catch(() => undefined);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => { act(listBackups); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, []);

  const when = (s: string) => new Date(s).toLocaleString('sv-SE').slice(0, 16);
  const files = b?.files ?? [];
  const working = busy || !!b?.running;
  return (
    <section className="card list-card">
      <div className="ops-head">
        <h2>{t('backup.title')}</h2>
        <div className="grow" />
        {b?.enabled && (
          <button className="primary act" type="button" disabled={working} onClick={() => act(createBackup, 'backup.done')}>
            <DatabaseBackup size={14} /> {t(b.running || (busy && b) ? 'backup.working' : 'backup.now')}
          </button>
        )}
      </div>
      {b && !b.enabled && <p className="muted">{t('backup.off')}</p>}
      {b?.enabled && (
        <>
          <p className="muted small">{t('backup.hint').replace('{n}', String(b.keep))}</p>
          {b.error && !error && <div className="error">{t('backup.lastFailed').replace('{t}', b.error_at ? when(b.error_at) : '')} {b.error}</div>}
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
          <table className="report">
            <thead><tr><th>{t('backup.at')}</th><th>{t('backup.kind')}</th><th className="num">{t('ops.size')}</th><th>{t('backup.file')}</th><th /></tr></thead>
            <tbody>
              {files.length === 0 && <tr><td colSpan={5} className="muted">{t('backup.empty')}</td></tr>}
              {files.map((f) => (
                <tr key={f.name}>
                  <td className="nowrap">{when(f.at)}</td>
                  <td><span className={f.kind === 'auto' ? 'badge-muted' : 'badge-info'}>{t(`backup.kind.${f.kind}` as TKey)}</span></td>
                  <td className="num">{bytes(f.size)}</td>
                  <td className="muted small">{f.name}</td>
                  <td className="ops-actions">
                    <a className="ghost act" href={backupURL(f.name)} download={f.name}><Download size={14} /> {t('backup.download')}</a>
                    <button className="ghost danger" type="button" disabled={working} title={t('backup.delete')} aria-label={`${t('backup.delete')} ${f.name}`} onClick={async () => {
                      if (await confirm({ title: t('backup.deleteAsk').replace('{t}', when(f.at)), body: t('backup.deleteBody'), confirmLabel: t('backup.delete'), danger: true })) act(() => deleteBackup(f.name), 'backup.deleted');
                    }}><Trash2 size={14} /></button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {b.uploads?.files > 0 && (
            <p className="muted small">
              {t('backup.uploads').replace('{n}', String(b.uploads.files)).replace('{s}', bytes(b.uploads.size))}{' '}
              <a href={backupURL('files.tar')} download="citus-files.tar">{t('backup.uploadsGet')}</a>
            </p>
          )}
          <p className="muted small">{t('backup.warning').replace('{d}', b.dir)}</p>
        </>
      )}
    </section>
  );
}
