import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { Plus } from 'lucide-react';
import { listJournal, type JournalEntry } from '../lib/api';
import { useChartAccounts } from '../lib/accounts';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { entryNo, entrySource, linkedNo, sourceNo } from '../lib/journal';
import { fmtUnits, toUnits } from '../lib/money';
import { PRESETS, presetRange, type Preset } from '../lib/reportPeriods';
import { useCompany } from '../lib/useCompany';
import { useRefreshOnFocus } from '../lib/refresh';
import { useUrlText } from '../lib/useUrlText';
import { Combobox, DatePicker, Select } from '../ui';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';

const PAGE = 50;
const TYPES = ['normal', 'adjusting', 'opening', 'closing', 'reversal'] as const;
const SOURCES = ['manual', 'ar', 'ap', 'bank', 'payroll', 'fx', 'close'] as const;

/**
 * The journal: every posted entry, newest first, filtered by period, type,
 * source, account and text. The filters live in the URL, so Back from an
 * entry returns to the same list.
 */
export default function JournalPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company, loaded } = useCompany(companyID);
  const { accounts } = useChartAccounts(companyID);
  const [params, setParams] = useSearchParams();
  const get = (k: string) => params.get(k) ?? '';
  const search = useUrlText();
  const { q } = search;
  const account = get('account'), type = get('type'), source = get('source');
  const period = get('period') as Preset | '';
  const range = !period
    ? { from: '', to: '' }
    : period === 'custom'
      ? { from: get('from'), to: get('to') }
      : presetRange(period, todayStr(), company?.FiscalYearStart);

  function patch(p: Record<string, string>) {
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      for (const [k, v] of Object.entries(p)) {
        if (v) next.set(k, v);
        else next.delete(k);
      }
      return next;
    }, { replace: true });
  }

  const [items, setItems] = useState<JournalEntry[]>([]);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [pages, setPages] = useState(1);
  const filterKey = [companyID, q, account, type, source, range.from, range.to].join('|');

  // A changed filter starts at the first page again (useUrlText waits for a pause in typing).
  useEffect(() => setPages(1), [filterKey]);
  useEffect(() => {
    if (!loaded) return;
    let live = true;
    setLoading(true);
    const h = setTimeout(() => {
      listJournal(companyID, { q: q.trim(), account, type, source, from: range.from, to: range.to, limit: PAGE, offset: (pages - 1) * PAGE })
        .then((r) => {
          if (!live) return;
          setError('');
          setItems((prev) => (pages === 1 ? r.items : [...prev, ...r.items]));
          setTotal(r.total);
        })
        .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')))
        .finally(() => live && setLoading(false));
    }, 20);
    return () => {
      live = false;
      clearTimeout(h);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filterKey, pages, loaded]);

  // Back after a while: the same rows again, as they are by now.
  const shown = useRef(items);
  shown.current = items;
  useRefreshOnFocus(async () => {
    if (loading) return;
    try {
      const r = await listJournal(companyID, { q: q.trim(), account, type, source, from: range.from, to: range.to, limit: Math.min(500, pages * PAGE), offset: 0 });
      if (shown.current !== items) return; // read again meanwhile
      setItems([...r.items, ...items.slice(500)]);
      setTotal(r.total);
    } catch {
      // What is there stays.
    }
  });

  const accountOpts = useMemo(
    () => [{ value: '', label: t('journal.allAccounts') }, ...accounts.map((a) => ({ value: a.code, label: `${a.code} · ${a.name}` }))],
    [accounts, t],
  );
  const filtered = !!(q || account || type || source || period);
  const canPost = !!company && company.Role !== 'viewer';
  const clear = () => {
    search.set('');
    setParams({}, { replace: true });
  };

  function status(e: JournalEntry) {
    if (e.corrected_by_id) return `${t('journal.correctedBy')} ${linkedNo(e, 'corrected_by')}`;
    if (e.reversed_by_id) return `${t('journal.reversedBy')} ${linkedNo(e, 'reversed_by')}`;
    if (e.corrects_id) return `${t('journal.corrects')} ${linkedNo(e, 'corrects')}`;
    if (e.reverses_id) return `${t('journal.reverses')} ${linkedNo(e, 'reverses')}`;
    return '';
  }

  return (
    <div className="page">
      <main className="content">
        <header className="page-head">
          <h1>{t('ledger.journal')}</h1>
          <span className="muted small">{t('journal.count').replace('{n}', String(total))}</span>
          <div className="grow" />
          {canPost && (
            <Link className="btn-primary-link" to={`/c/${companyID}/entries/new`}>
              <Plus size={16} /> {t('je.new')}
            </Link>
          )}
        </header>

        <section className="card report-filters journal-filters">
          <label className="report-filter journal-search">
            <span>{t('journal.search')}</span>
            <input {...search.input} placeholder={t('journal.searchPh')} autoComplete="off" />
          </label>
          <label className="report-filter">
            <span>{t('ledger.date')}</span>
            <Select value={period} ariaLabel={t('ledger.date')}
              onChange={(v) => patch(v === 'custom' ? { period: v, from: range.from, to: range.to || todayStr() } : { period: v, from: '', to: '' })}
              options={[{ value: '', label: t('journal.allDates') }, ...PRESETS.map((p) => ({ value: p as string, label: t(`report.preset.${p}` as TKey) }))]} />
          </label>
          {period === 'custom' && (
            <>
              <label className="report-filter report-filter-date">
                <span>{t('report.from')}</span>
                <DatePicker value={range.from} onChange={(v) => patch({ from: v })} ariaLabel={t('report.from')} />
              </label>
              <label className="report-filter report-filter-date">
                <span>{t('report.to')}</span>
                <DatePicker value={range.to} onChange={(v) => patch({ to: v })} ariaLabel={t('report.to')} />
              </label>
            </>
          )}
          <label className="report-filter">
            <span>{t('ledger.entryType')}</span>
            <Select value={type} ariaLabel={t('ledger.entryType')} onChange={(v) => patch({ type: v })}
              options={[{ value: '', label: t('journal.allTypes') }, ...TYPES.map((x) => ({ value: x as string, label: t(`journal.type.${x}`) }))]} />
          </label>
          <label className="report-filter">
            <span>{t('journal.source')}</span>
            <Select value={source} ariaLabel={t('journal.source')} onChange={(v) => patch({ source: v })}
              options={[{ value: '', label: t('journal.allSources') }, ...SOURCES.map((x) => ({ value: x as string, label: t(`journal.src.${x}` as TKey) }))]} />
          </label>
          <label className="report-filter journal-account">
            <span>{t('ledger.account')}</span>
            <Combobox value={account} onChange={(v) => patch({ account: v })} options={accountOpts}
              placeholder={t('journal.allAccounts')} ariaLabel={t('ledger.account')} />
          </label>
          {filtered && (
            <button className="ghost" onClick={clear}>{t('journal.clear')}</button>
          )}
        </section>

        <ActionError text={error} />

        <section className="card">
          <table className={`report journal${loading && items.length ? ' stale' : ''}`}>
            <thead>
              <tr>
                <th>{t('ledger.entryId')}</th>
                <th>{t('ledger.date')}</th>
                <th>{t('ledger.entryType')}</th>
                <th>{t('ledger.memo')}</th>
                <th>{t('journal.source')}</th>
                <th className="num">{t('journal.amount')}{company ? ` (${company.BaseCurrency})` : ''}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {items.length === 0 && (
                <EmptyRow cols={7} loading={loading} onClear={filtered ? clear : undefined} title={t('journal.empty')}
                  action={canPost ? { label: t('je.new'), onClick: () => navigate(`/c/${companyID}/entries/new`) } : undefined} />
              )}
              {items.map((e) => (
                <tr key={e.id} className={`clickable${e.reversed_by_id ? ' muted' : ''}`}
                  onClick={() => navigate(`/c/${companyID}/entries/${e.id}`)}>
                  <td className="nowrap">
                    <Link to={`/c/${companyID}/entries/${e.id}`} onClick={(ev) => ev.stopPropagation()}>{entryNo(e)}</Link>
                  </td>
                  <td className="nowrap">{e.entry_date}</td>
                  <td className="nowrap">{t(`journal.type.${e.entry_type}`)}</td>
                  <td>{e.memo || e.line_memo}</td>
                  <td className="nowrap">{entrySource(e, t)} <span className="muted">{sourceNo(e)}</span></td>
                  <td className="num">{fmtUnits(toUnits(e.total))}</td>
                  <td className="muted small nowrap">{status(e)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {items.length < total && (
            <button className="ghost" disabled={loading} onClick={() => setPages((n) => n + 1)}>
              {t('journal.more')} ({items.length}/{total})
            </button>
          )}
        </section>
      </main>
    </div>
  );
}
