import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { isConflict, nextEntryNo } from '../lib/api';
import EditConflict from '../components/EditConflict';
import { todayStr } from '../lib/fiscalYear';
import { entryNo } from '../lib/journal';
import { useLeaveGuard } from '../lib/leaveGuard';
import { useLang, type TKey } from '../lib/i18n';
import { formatNumber, getNumbering, putNumbering, type Numbering, type NumberingRow } from '../lib/numbering';
import { useCompany } from '../lib/useCompany';
import { Button, Checkbox, Select, toast } from '../ui';
import ActionError from '../components/ActionError';

/** What was changed in a row; next is the text typed, if any. */
type Edit = Partial<Pick<NumberingRow, 'prefix' | 'yearly' | 'digits'>> & { next?: string };
const keyOf = (r: NumberingRow) => `${r.module}.${r.type}`;

/** How documents are numbered, all types in one table. Changes affect new documents only. */
export default function NumberingPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company, loaded } = useCompany(companyID);
  const canEdit = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');
  const [data, setData] = useState<Numbering | null>(null);
  const [edits, setEdits] = useState<Record<string, Edit>>({});
  const [journal, setJournal] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  /** Somebody else changed the numbering. */
  const [conflict, setConflict] = useState(false);

  useEffect(() => {
    let live = true;
    getNumbering(companyID).then((n) => live && setData(n))
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    // An example only; without it there is a dash.
    nextEntryNo(companyID, todayStr()).then((n) => live && setJournal(n.entry_no ? entryNo(n) : '')).catch(() => {});
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  const rows = (data?.items ?? []).map((saved) => {
    const e = edits[keyOf(saved)] ?? {};
    const r = { ...saved, ...e, prefix: (e.prefix ?? saved.prefix).trim() };
    const counter = r.yearly ? saved.next_yearly : saved.next;
    const next = e.next ?? String(counter);
    const valid = /^[1-9]\d{0,13}$/.test(next);
    const lead = r.yearly ? `${r.prefix}${data?.year}-` : r.prefix;
    return {
      ...r,
      key: keyOf(saved),
      was: { prefix: saved.prefix, yearly: saved.yearly, digits: saved.digits },
      text: e.prefix ?? saved.prefix,
      next,
      valid,
      lead,
      newNext: valid && Number(next) !== counter ? Number(next) : undefined,
      sample: valid ? formatNumber(lead, Number(next), r.digits) : '',
      changed: r.prefix !== saved.prefix || r.yearly !== saved.yearly || r.digits !== saved.digits || next !== String(counter),
    };
  });
  const changed = rows.filter((r) => r.changed);
  useLeaveGuard(changed.length > 0);
  const label = (r: { module: string; type: string }) => t(`numbering.${r.module}.${r.type}` as TKey);
  const twins = rows.filter((r) => rows.some((x) => x.key !== r.key && x.lead === r.lead));

  function edit(key: string, e: Edit) {
    setError('');
    setEdits((prev) => ({ ...prev, [key]: { ...prev[key], ...e } }));
  }

  async function loadLatest() {
    try {
      setData(await getNumbering(companyID));
      setEdits({});
      setConflict(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  async function save() {
    const bad = changed.find((r) => !r.valid);
    if (bad) {
      setError(t('numbering.badNext').replace('{doc}', label(bad)));
      return;
    }
    setBusy(true);
    setError('');
    try {
      setData(await putNumbering(companyID, changed.map((r) => ({
        module: r.module, type: r.type, prefix: r.prefix, yearly: r.yearly, digits: r.digits, next: r.newNext, was: r.was,
      }))));
      setEdits({});
      toast.success(t('numbering.saved'));
    } catch (e) {
      if (isConflict(e)) setConflict(true);
      else setError(e instanceof Error ? e.message : t('admin.saveFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content fx-page num-page">
        <div className="ops-head">
          <h2>{t('nav.numbering')}</h2>
          <Link className="pill" to={`/c/${companyID}/numbering/check`}>{t('numcheck.title')}</Link>
        </div>
        <ActionError text={error} />
        {conflict && <EditConflict onLoad={loadLatest} />}
        {!data && !error && <p className="muted">{t('common.loading')}</p>}
        {data && (
          <section className="card list-card">
            <p className="muted small">{t('numbering.intro')}{loaded && !canEdit && ` ${t('numbering.readOnly')}`}</p>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('numbering.doc')}</th>
                  <th>{t('numbering.prefix')}</th>
                  <th>{t('numbering.yearly')}</th>
                  <th>{t('numbering.digits')}</th>
                  <th>{t('numbering.next')}</th>
                  <th>{t('numbering.sample')}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.key}>
                    <td className="nowrap">{label(r)}</td>
                    <td>
                      <input value={r.text} maxLength={20} disabled={!canEdit} autoComplete="off" spellCheck={false}
                        aria-label={`${label(r)} ${t('numbering.prefix')}`} onChange={(e) => edit(r.key, { prefix: e.target.value })} />
                    </td>
                    <td>
                      <Checkbox checked={r.yearly} disabled={!canEdit} ariaLabel={`${label(r)} ${t('numbering.yearly')}`}
                        onChange={(yearly) => edit(r.key, { yearly, next: undefined })} />
                    </td>
                    <td>
                      <Select value={String(r.digits)} disabled={!canEdit} ariaLabel={`${label(r)} ${t('numbering.digits')}`}
                        onChange={(v) => edit(r.key, { digits: Number(v) })}
                        options={[...new Set([1, 2, 3, 4, 5, 6, 7, 8, r.digits])].map((n) => ({ value: String(n), label: String(n) }))} />
                    </td>
                    <td>
                      <input className="num" inputMode="numeric" value={r.next} disabled={!canEdit} autoComplete="off"
                        aria-label={`${label(r)} ${t('numbering.next')}`} aria-invalid={!r.valid}
                        onChange={(e) => edit(r.key, { next: e.target.value.trim() })} />
                    </td>
                    <td className="nowrap num-sample">{r.sample || '—'}</td>
                  </tr>
                ))}
                <tr className="num-fixed">
                  <td className="nowrap">{t('nav.cheques')}</td>
                  <td colSpan={4} className="muted">{t('numbering.chequeNote')}</td>
                  <td className="nowrap"><Link to={`/c/${companyID}/cheques`}>{t('numbering.chequeLink')}</Link></td>
                </tr>
                <tr className="num-fixed">
                  <td className="nowrap">{t('numbering.journal')}</td>
                  <td colSpan={4} className="muted">{t('numbering.journalNote')}</td>
                  <td className="nowrap num-sample">{journal || '—'}</td>
                </tr>
              </tbody>
            </table>
            {twins.length > 0 && <p className="je-warn">{t('numbering.twins').replace('{docs}', twins.map(label).join(t('numbering.sep')))}</p>}
            {canEdit && (
              <div className="num-actions">
                <Button variant="primary" onClick={save} disabled={busy || changed.length === 0}>{t('common.save')}</Button>
                <Button onClick={() => { setEdits({}); setError(''); }} disabled={busy || changed.length === 0}>{t('common.cancel')}</Button>
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  );
}
