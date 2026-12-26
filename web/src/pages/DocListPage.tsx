import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, Navigate, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowDown, ArrowUp, Plus } from 'lucide-react';
import { listParties } from '../lib/api';
import { COLL, CREATE, KINDS, newPath, pageDocs, useDocText, type DocKind, type DocPage, type DocRow, type Mod } from '../lib/docs';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { NO_AUTOFILL } from '../lib/noAutofill';
import { useLatest } from '../lib/latest';
import { useRefreshOnFocus } from '../lib/refresh';
import { useUrlText } from '../lib/useUrlText';
import { usePageTitle } from '../lib/pageTitle';
import { partyOptions } from '../lib/partyLabel';
import { PRESETS, presetRange, type Preset } from '../lib/reportPeriods';
import type { Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { AllocStatusBadge, Combobox, DatePicker, DocStatusBadge, Select } from '../ui';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';

const PAGE = 50;
/** Status filters per list; the value is what the server is asked for. */
const STATUSES: Record<DocKind, Record<string, string>> = {
  docs: { open: 'posted,partial', overdue: 'overdue', paid: 'paid', void: 'void' },
  payments: { unallocated: 'unallocated', allocated: 'allocated', void: 'void' },
  credits: { unallocated: 'unallocated', allocated: 'allocated', void: 'void' },
};

const daysBetween = (a: string, b: string) => Math.round((Date.parse(b) - Date.parse(a)) / 86400000);

interface Summary {
  open: DocPage;
  overdue: DocPage;
  unapplied: DocPage;
}

/**
 * Accounts receivable or payable: what is owed at a glance, and the
 * documents, payments and credits. Tab, filters and sorting live in the URL, so Back from a
 * document returns to the same list.
 */
export default function DocListPage({ mod }: { mod: Mod }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const { company, loaded } = useCompany(companyID);
  const [params, setParams] = useSearchParams();
  const base = `/c/${companyID}/${mod}`;
  const get = (k: string) => params.get(k) ?? '';
  const tab = KINDS.find((k) => COLL[mod][k] === get('tab')) ?? 'docs';
  const search = useUrlText();
  const { q } = search;
  const party = get('party');
  const status = STATUSES[tab][get('status')] ? get('status') : '';
  const sort = get('sort') || '-date';
  const period = get('period') as Preset | '';
  const range = !period
    ? { from: '', to: '' }
    : period === 'custom'
      ? { from: get('from'), to: get('to') }
      : presetRange(period, todayStr(), company?.FiscalYearStart);
  usePageTitle(m('title'), company?.Name);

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
  const show = (kind: DocKind, st = '') => patch({ tab: kind === 'docs' ? '' : COLL[mod][kind], status: st, sort: '' });

  const [customers, setCustomers] = useState<Party[]>([]);
  const [summary, setSummary] = useState<Summary | null>(null);
  const [counts, setCounts] = useState<Partial<Record<DocKind, number>>>({});
  const [error, setError] = useState('');

  const latest = useLatest();
  async function readSummary() {
    const live = latest();
    const [people, open, overdue, unapplied, credits] = await Promise.all([
      listParties(companyID, mod === 'ar' ? 'customer' : 'vendor'),
      pageDocs(companyID, mod, 'docs', { limit: 1, status: 'posted,partial' }),
      pageDocs(companyID, mod, 'docs', { limit: 1, status: 'overdue' }),
      pageDocs(companyID, mod, 'payments', { limit: 1, status: 'unallocated' }),
      pageDocs(companyID, mod, 'credits', { limit: 1 }),
    ]);
    if (!live()) return;
    setCustomers(people ?? []);
    setSummary({ open, overdue, unapplied });
    setCounts({ docs: open.status_counts.all, payments: unapplied.status_counts.all, credits: credits.status_counts.all });
  }
  useEffect(() => {
    let live = true;
    setSummary(null);
    setCounts({});
    readSummary().catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // The list. Rows carry the tab they were read for, so a switched tab never
  // shows the other kind's rows.
  const [data, setData] = useState<{ tab: DocKind; rows: DocRow[]; page: DocPage } | null>(null);
  const [loading, setLoading] = useState(true);
  const query = {
    limit: PAGE, q: q.trim(), party, sort, from: range.from, to: range.to,
    status: status ? STATUSES[tab][status] : '',
  };
  const key = JSON.stringify([companyID, mod, tab, query]);
  useEffect(() => {
    if (!loaded) return;
    let live = true;
    setLoading(true);
    const h = setTimeout(() => {
      pageDocs(companyID, mod, tab, query)
        .then((page) => {
          if (!live) return;
          setError('');
          setData({ tab, rows: page.items, page });
        })
        .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')))
        .finally(() => live && setLoading(false));
    }, 20);
    return () => {
      live = false;
      clearTimeout(h);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, loaded]);

  // Back after a while: the same rows again, as they are by now.
  const shownKey = useRef(key);
  shownKey.current = key;
  useRefreshOnFocus(async () => {
    if (!data || loading) return;
    readSummary().catch(() => {});
    try {
      const page = await pageDocs(companyID, mod, tab, { ...query, limit: Math.min(500, Math.max(PAGE, data.rows.length)) });
      setData((d) => (d === data && shownKey.current === key ? { tab, rows: page.items, page } : d));
    } catch {
      // What is there stays.
    }
  });

  async function more() {
    const cursor = data?.page.next_cursor;
    if (!cursor) return;
    setLoading(true);
    try {
      const page = await pageDocs(companyID, mod, tab, { ...query, cursor });
      setData((d) => (d && d.page.next_cursor === cursor ? { tab: d.tab, rows: [...d.rows, ...page.items], page } : d));
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    } finally {
      setLoading(false);
    }
  }

  const customerOpts = useMemo(
    () => [{ value: '', label: m('allParties') }, ...partyOptions(customers, t('party.bothMark'))],
    [customers, t], // eslint-disable-line react-hooks/exhaustive-deps
  );
  // Old links: the forms were on this page.
  const wanted = KINDS.find((k) => CREATE[mod][k] === get('new'));
  if (wanted) return <Navigate to={newPath(companyID, mod, wanted)} replace />;

  const partyKey: TKey = mod === 'ar' ? 'party.customer' : 'party.vendor';
  const canPost = !!company && company.Role !== 'viewer';
  const cur = company?.BaseCurrency ?? '';
  const shown = data?.tab === tab ? data : null;
  const rows = shown?.rows ?? [];
  const filtered = !!(q || party || status || period);
  const clear = () => {
    search.set('');
    patch({ q: '', status: '', party: '', period: '', from: '', to: '' });
  };
  const inv = tab === 'docs';
  const today = todayStr();
  const money = (v: string, c: string) => `${fmtUnits(toUnits(v))}${c !== cur ? ` ${c}` : ''}`;
  const cols = 7 + Number(inv) * 2;

  function card(label: 'unpaid' | 'overdue' | 'unapplied', page: DocPage | undefined, on: boolean, open: () => void, tone = '') {
    const totals = page?.totals.filter((x) => toUnits(x.balance) !== 0n) ?? [];
    return (
      <button type="button" className={`card ar-stat ${tone} ${on ? 'on' : ''}`} aria-pressed={on} onClick={open}>
        <span className="ar-stat-label">{m(label)}</span>
        <span className="ar-stat-amount">
          {!page ? '…' : totals.length === 0 ? `0.00 ${cur}` : totals.map((x) => <span key={x.currency}>{fmtUnits(toUnits(x.balance))} {x.currency}</span>)}
        </span>
        <span className="muted small">{page ? m('nDocs').replace('{n}', String(page.total_count)) : ''}</span>
      </button>
    );
  }

  function head(label: string, by: string, num = false) {
    const dir = sort === by ? 'up' : sort === `-${by}` ? 'down' : '';
    // Dates and amounts start with the latest / largest; text from A.
    const first = by === 'number' || by === 'party' || by === 'due' ? by : `-${by}`;
    return (
      <th className={num ? 'num' : undefined} aria-sort={dir === 'up' ? 'ascending' : dir === 'down' ? 'descending' : undefined}>
        <button type="button" className="ar-sort" onClick={() => patch({ sort: dir === '' ? first : dir === 'up' ? `-${by}` : by })}>
          {label}{dir === 'up' && <ArrowUp size={14} aria-hidden />}{dir === 'down' && <ArrowDown size={14} aria-hidden />}
        </button>
      </th>
    );
  }

  return (
    <div className="page">
      <main className="content">
        <header className="page-head">
          <h1>{m('title')}</h1>
          <div className="grow" />
          {canPost && !inv && <Link className="btn-primary-link" to={newPath(companyID, mod, tab)}><Plus size={16} /> {m(`new.${tab}`)}</Link>}
          {canPost && inv && (
            <>
              <Link className="ghost act" to={newPath(companyID, mod, 'payments')}>{m('new.payments')}</Link>
              <Link className="btn-primary-link" to={newPath(companyID, mod, 'docs')}><Plus size={16} /> {m('new.docs')}</Link>
            </>
          )}
        </header>

        <div className="ar-stats">
          {card('unpaid', summary?.open, inv && status === 'open', () => show('docs', 'open'))}
          {card('overdue', summary?.overdue, inv && status === 'overdue', () => show('docs', 'overdue'), summary?.overdue.total_count ? 'late' : '')}
          {card('unapplied', summary?.unapplied, tab === 'payments' && status === 'unallocated', () => show('payments', 'unallocated'))}
        </div>

        <div className="report-tabs" role="tablist">
          {KINDS.map((k) => (
            <button key={k} role="tab" aria-selected={tab === k} className={`pill ${tab === k ? 'active' : ''}`} onClick={() => show(k)}>
              {m(`tab.${k}`)}{counts[k] !== undefined && ` (${counts[k]})`}
            </button>
          ))}
        </div>

        <section className="card report-filters journal-filters">
          <label className="report-filter journal-search">
            <span>{t('journal.search')}</span>
            <input {...search.input} placeholder={m('searchPh')} autoComplete="off" {...NO_AUTOFILL} />
          </label>
          <label className="report-filter">
            <span>{t('doc.status')}</span>
            <Select value={status} onChange={(v) => patch({ status: v })} ariaLabel={t('doc.status')}
              options={['', ...Object.keys(STATUSES[tab])].map((s) => ({ value: s, label: t(`ar.st.${s || 'all'}` as TKey) }))} />
          </label>
          <label className="report-filter">
            <span>{t('doc.date')}</span>
            <Select value={period} ariaLabel={t('doc.date')}
              onChange={(v) => patch(v === 'custom' ? { period: v, from: range.from, to: range.to || today } : { period: v, from: '', to: '' })}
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
          <label className="report-filter journal-account">
            <span>{t(partyKey)}</span>
            <Combobox value={party} onChange={(v) => patch({ party: v })} options={customerOpts}
              placeholder={m('allParties')} ariaLabel={t(partyKey)} />
          </label>
          {filtered && (
            <button className="ghost" onClick={clear}>{t('journal.clear')}</button>
          )}
        </section>

        <ActionError text={error} />

        <section className="card ar-list">
          <table className={`report journal${loading && rows.length ? ' stale' : ''}`}>
            <thead>
              <tr>
                {head(m(`no.${tab}`), 'number')}
                {head(t(partyKey), 'party')}
                {head(t('doc.date'), 'date')}
                {inv && head(t('doc.due'), 'due')}
                <th>{t('doc.status')}</th>
                {head(m('total'), 'total', true)}
                <th className="num">{inv ? m('paid') : t('alloc.allocated')}</th>
                {head(t(inv ? 'doc.owing' : 'alloc.unallocated'), 'balance', true)}
                {inv && <th />}
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <EmptyRow cols={cols} loading={!shown || loading} onClear={filtered ? clear : undefined} title={m(`none.${tab}`)}
                  action={canPost ? { label: m(`new.${tab}`), onClick: () => navigate(newPath(companyID, mod, tab)) } : undefined} />
              )}
              {rows.map((r) => {
                const open = r.status !== 'void' && toUnits(r.left) > 0n;
                const late = inv && open && !!r.due_date && r.due_date < today ? daysBetween(r.due_date, today) : 0;
                const to = `${base}/${COLL[mod][tab]}/${r.id}`;
                return (
                  <tr key={r.id} className={`clickable${r.status === 'void' ? ' muted' : ''}`} onClick={() => navigate(to)}>
                    <td className="nowrap"><Link to={to} onClick={(e) => e.stopPropagation()}>{r.no}</Link>
                      {/* Our number is automatic; the vendor's is the one on paper. */}
                      {mod === 'ap' && r.reference && <span className="muted small"> · {r.reference}</span>}
                    </td>
                    <td>{r.party_name || '—'}</td>
                    <td className="nowrap">{r.date}</td>
                    {inv && (
                      <td className="nowrap">
                        {r.due_date || '—'}
                        {late > 0 && <span className="ar-late"> · {m('daysLate').replace('{n}', String(late))}</span>}
                      </td>
                    )}
                    <td className="nowrap">
                      {inv ? <DocStatusBadge status={r.status} /> : <AllocStatusBadge status={r.status} amount={r.total} unallocated={r.left} />}
                    </td>
                    <td className="num nowrap">{money(r.total, r.currency)}</td>
                    <td className="num nowrap">{money(r.used, r.currency)}</td>
                    <td className="num nowrap"><b>{r.status === 'void' ? '—' : money(r.left, r.currency)}</b></td>
                    {inv && (
                      <td className="num nowrap">
                        {canPost && open && (
                          <Link to={`${base}/${COLL[mod].payments}/new?doc=${r.id}`} onClick={(e) => e.stopPropagation()}>{m('pay')}</Link>
                        )}
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
            {shown && rows.length > 0 && (
              <tfoot>
                {shown.page.totals.map((x) => (
                  <tr key={x.currency} className="report-total">
                    <td colSpan={inv ? 5 : 4}>{t('common.total')} ({x.currency})</td>
                    <td className="num">{fmtUnits(toUnits(x.total))}</td>
                    <td className="num">{fmtUnits(toUnits(x.total) - toUnits(x.balance))}</td>
                    <td className="num">{fmtUnits(toUnits(x.balance))}</td>
                    {inv && <td />}
                  </tr>
                ))}
              </tfoot>
            )}
          </table>
          {shown?.page.next_cursor && (
            <button className="ghost" disabled={loading} onClick={more}>
              {t('journal.more')} ({rows.length}/{shown.page.total_count})
            </button>
          )}
        </section>
      </main>
    </div>
  );
}
