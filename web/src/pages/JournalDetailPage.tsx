import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Copy, PencilLine, Printer, Undo2 } from 'lucide-react';
import { getJournalEntry, listParties, listPeriods, reverseEntry, type JournalEntryDetail } from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { entrySources } from '../lib/intake';
import { entryNo, entrySource, isEditableContent, linkedNo, sourceNo } from '../lib/journal';
import { fmtUnits, toUnits } from '../lib/money';
import { hasBadDate } from '../lib/validity';
import { useCompany } from '../lib/useCompany';
import { DatePicker, toast } from '../ui';
import ActionError from '../components/ActionError';

/**
 * One posted journal entry: its lines, what it reverses or corrects, and the
 * ways on from it — copy it into a new entry, correct it (reverse and post a
 * replacement together), reverse it, print it. A posted entry never changes.
 */
export default function JournalDetailPage() {
  const { companyID = '', entryID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  const base = `/c/${companyID}/entries`;
  const [d, setD] = useState<JournalEntryDetail | null>(null);
  const [names, setNames] = useState<Record<string, string>>({});
  const [sources, setSources] = useState<{ document_id: string; file_name: string }[]>([]);
  const [error, setError] = useState('');
  const [reversing, setReversing] = useState(false);
  const [revDate, setRevDate] = useState('');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    setD(null);
    setSources([]);
    // Links to other pages; the entry can be read without them.
    entrySources(companyID, entryID).then((x) => live && setSources(x ?? [])).catch(() => {});
    setError('');
    setReversing(false);
    setReason('');
    getJournalEntry(companyID, entryID)
      .then((x) => {
        if (!live) return;
        setD(x);
        if (x.lines.some((l) => l.contact_id)) {
          // Without the names the contacts are left out.
          listParties(companyID, 'all')
            .then((ps) => live && setNames(Object.fromEntries((ps ?? []).map((p) => [p.id, p.name]))))
            .catch(() => {});
        }
      })
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, entryID]);

  /** Reverse on the entry's own date while its period is open, else today. */
  async function startReverse() {
    if (!d) return;
    setReversing(true);
    setRevDate(todayStr() < d.entry_date ? d.entry_date : todayStr());
    try {
      const open = (await listPeriods(companyID)).some((p) => p.status === 'open' && p.start_date <= d.entry_date && d.entry_date <= p.end_date);
      if (open) setRevDate(d.entry_date);
    } catch {
      // Keep today; the server checks the period anyway.
    }
  }

  async function reverse() {
    if (!d) return;
    if (hasBadDate()) return setError(t('ui.date.invalid'));
    setBusy(true);
    setError('');
    try {
      const r = await reverseEntry(companyID, d.id, {
        reverse_date: revDate,
        reason: reason.trim() || `${t('journal.reverseOf')} ${entryNo(d)}`,
        idempotency_key: `web:rev:${d.id}`,
      });
      toast.success(`${t('journal.reversedOk')} ${entryNo(r)}`);
      navigate(`${base}/${r.entry_id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    } finally {
      setBusy(false);
    }
  }

  const amt = (s: string) => (toUnits(s) === 0n ? '' : fmtUnits(toUnits(s)));
  const canPost = !!company && company.Role !== 'viewer';
  const foreign = !!d && !!company && d.lines.some((l) => l.currency !== company.BaseCurrency);
  const contacts = !!d?.lines.some((l) => l.contact_id);
  const taxed = !!d?.lines.some((l) => l.tax_code);
  const memos = !!d?.lines.some((l) => l.memo);
  const sum = (k: 'debit' | 'credit' | 'base_debit' | 'base_credit') =>
    fmtUnits((d?.lines ?? []).reduce((s, l) => s + toUnits(l[k]), 0n));
  const lead = 1 + Number(memos) + Number(contacts) + Number(taxed);
  const editable = !!d && isEditableContent(d);

  return (
    <div className="page">
      <main className="content je-page">
        <header className="page-head no-print">
          <Link className="ghost back-link" to={base}><ArrowLeft size={14} /> {t('ledger.journal')}</Link>
          <div className="grow" />
          {d && canPost && editable && (
            <Link className="ghost act" to={`${base}/new?copy=${d.id}`}><Copy size={14} /> {t('je.copy')}</Link>
          )}
          {d && canPost && editable && d.reversible && (
            <Link className="ghost act" to={`${base}/new?correct=${d.id}`}><PencilLine size={14} /> {t('je.correct')}</Link>
          )}
          {d && canPost && d.reversible && !reversing && (
            <button className="ghost act" onClick={startReverse}><Undo2 size={14} /> {t('ledger.reverse')}</button>
          )}
          {d && <button className="ghost act" onClick={() => window.print()}><Printer size={14} /> {t('report.print')}</button>}
        </header>

        <ActionError text={error} className="no-print" />
        {!d && !error && <p className="muted">{t('common.loading')}</p>}

        {d && reversing && (
          <section className="card entry-head je-reverse no-print">
            <div className="fld">
              <span>{t('journal.reverseDate')}</span>
              <DatePicker value={revDate} onChange={setRevDate} min={d.entry_date} ariaLabel={t('journal.reverseDate')} />
            </div>
            <div className="fld grow">
              <span>{t('journal.reverseReason')}</span>
              <input value={reason} onChange={(e) => setReason(e.target.value)} placeholder={`${t('journal.reverseOf')} ${entryNo(d)}`} autoFocus />
            </div>
            <button className="danger" disabled={busy || !revDate} onClick={reverse}>{busy ? '…' : t('je.confirmReverse')}</button>
            <button className="ghost" onClick={() => setReversing(false)}>{t('common.cancel')}</button>
          </section>
        )}

        {d && (
          <section className="card report-sheet je-sheet">
            <header className="je-title">
              <div>
                <h1>{t('je.entry')} {entryNo(d)}</h1>
                <p className="je-memo">{d.memo || <span className="muted">{t('je.noMemo')}</span>}</p>
              </div>
              <dl className="je-facts">
                <div><dt>{t('ledger.date')}</dt><dd>{d.entry_date}</dd></div>
                <div><dt>{t('ledger.entryType')}</dt><dd>{t(`journal.type.${d.entry_type}`)}</dd></div>
                <div><dt>{t('journal.source')}</dt><dd>{entrySource(d, t)} {sourceNo(d)}</dd></div>
                {sources.length > 0 && (
                  <div>
                    <dt>{t('intake.source')}</dt>
                    <dd>{sources.map((s) => <Link key={s.document_id} to={`/c/${companyID}/intake/${s.document_id}?entry=${d.id}`}>{s.file_name}</Link>)}</dd>
                  </div>
                )}
              </dl>
            </header>

            {(d.reverses_id || d.reversed_by_id || d.corrects_id || d.corrected_by_id) && (
              <p className="je-links">
                {d.reverses_id && <Link to={`${base}/${d.reverses_id}`}>{t('journal.reverses')} {linkedNo(d, 'reverses')}</Link>}
                {d.corrects_id && <Link to={`${base}/${d.corrects_id}`}>{t('journal.corrects')} {linkedNo(d, 'corrects')}</Link>}
                {d.reversed_by_id && <Link to={`${base}/${d.reversed_by_id}`}>{t('journal.reversedBy')} {linkedNo(d, 'reversed_by')}</Link>}
                {d.corrected_by_id && <Link to={`${base}/${d.corrected_by_id}`}>{t('journal.correctedBy')} {linkedNo(d, 'corrected_by')}</Link>}
              </p>
            )}

            <table className="stmt">
              <thead>
                <tr>
                  <th>{t('ledger.account')}</th>
                  {memos && <th>{t('ledger.memo')}</th>}
                  {contacts && <th>{t('je.contact')}</th>}
                  {taxed && <th>{t('doc.tax')}</th>}
                  <th className="num">{t('ledger.debit')}</th>
                  <th className="num">{t('ledger.credit')}</th>
                  {foreign && <th className="num">{t('ledger.currency')}</th>}
                  {foreign && <th className="num">{t('ledger.rate')}</th>}
                  {foreign && <th className="num">{t('journal.baseDebit')}</th>}
                  {foreign && <th className="num">{t('journal.baseCredit')}</th>}
                </tr>
              </thead>
              <tbody>
                {d.lines.map((l, i) => (
                  <tr key={i}>
                    <td>{l.account_code} · {l.account_name}</td>
                    {memos && <td>{l.memo}</td>}
                    {contacts && <td>{l.contact_id ? names[l.contact_id] ?? '…' : ''}</td>}
                    {taxed && <td>{l.tax_code}</td>}
                    <td className="num">{amt(l.debit)}</td>
                    <td className="num">{amt(l.credit)}</td>
                    {foreign && <td className="num">{l.currency}</td>}
                    {foreign && <td className="num">{parseFloat(l.rate)}</td>}
                    {foreign && <td className="num">{amt(l.base_debit)}</td>}
                    {foreign && <td className="num">{amt(l.base_credit)}</td>}
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="stmt-summary">
                  <td colSpan={lead}>{t('common.total')}</td>
                  {/* Lines in several currencies have no common total. */}
                  <td className="num">{!foreign || editable ? sum('debit') : ''}</td>
                  <td className="num">{!foreign || editable ? sum('credit') : ''}</td>
                  {foreign && <td colSpan={2} />}
                  {foreign && <td className="num">{sum('base_debit')}</td>}
                  {foreign && <td className="num">{sum('base_credit')}</td>}
                </tr>
              </tfoot>
            </table>

            {!d.reversible && !d.reversed_by_id && (
              <p className="muted small no-print">
                {d.entry_type === 'closing' || d.entry_type === 'reversal'
                  ? t('journal.noReverseSystem')
                  : t('journal.noReverseModule').replace('{m}', entrySource(d, t))}
              </p>
            )}
          </section>
        )}
      </main>
    </div>
  );
}
