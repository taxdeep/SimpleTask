import { useEffect, useRef, useState } from 'react';
import { Link, Navigate, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { Plus } from 'lucide-react';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';
import ReportActions, { type ReportFile } from '../components/ReportActions';
import SortHead from '../components/SortHead';
import Amounts from '../components/party/Amounts';
import { useDocText, type Mod } from '../lib/docs';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { usePageTitle } from '../lib/pageTitle';
import { PARTY_KIND, pageParties, partyPath, type PartyPage } from '../lib/parties';
import { partyListTable } from '../lib/partyExport';
import { readAll } from '../lib/readAll';
import { useRefreshOnFocus } from '../lib/refresh';
import { useCompany } from '../lib/useCompany';
import { useUrlText } from '../lib/useUrlText';
import { Badge, SearchBox, Select } from '../ui';

const PAGE = 50;
const STATUSES = ['', 'has_balance', 'overdue', 'inactive'] as const;

/** Customers or vendors: what each owes or is owed, late or not. Filters and sorting live in the URL. */
export default function PartyListPage({ mod }: { mod: Mod }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const { search } = useLocation();
  const { company } = useCompany(companyID);
  const [params, setParams] = useSearchParams();
  const kind = PARTY_KIND[mod];
  const title = t(mod === 'ar' ? 'nav.customers' : 'nav.vendors');
  const box = useUrlText();
  const { q } = box;
  const status = STATUSES.find((s) => s === params.get('status')) ?? '';
  const currency = params.get('cur') ?? '';
  const sort = params.get('sort') || 'party';
  usePageTitle(title, company?.Name);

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

  const [page, setPage] = useState<PartyPage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [exportError, setExportError] = useState('');
  const query = { limit: PAGE, q: q.trim(), status, currency, sort };
  const key = JSON.stringify([companyID, mod, query]);
  const failed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  useEffect(() => {
    let live = true;
    setLoading(true);
    const h = setTimeout(() => {
      pageParties(companyID, mod, query)
        .then((x) => {
          if (!live) return;
          setError('');
          setPage(x);
        })
        .catch((e) => live && failed(e))
        .finally(() => live && setLoading(false));
    }, 20);
    return () => {
      live = false;
      clearTimeout(h);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  // Back after a while: the same rows again, as they are by now.
  const shownKey = useRef(key);
  shownKey.current = key;
  useRefreshOnFocus(async () => {
    if (!page || loading) return;
    try {
      const next = await pageParties(companyID, mod, { ...query, limit: Math.min(500, Math.max(PAGE, page.items.length)) });
      setPage((p) => (p === page && shownKey.current === key ? next : p));
    } catch {
      // What is there stays.
    }
  });

  async function more() {
    const cursor = page?.next_cursor;
    if (!cursor) return;
    setLoading(true);
    try {
      const next = await pageParties(companyID, mod, { ...query, cursor });
      if (shownKey.current === key) setPage((p) => (p && p.next_cursor === cursor ? { ...next, items: [...p.items, ...next.items] } : p));
    } catch (e) {
      if (shownKey.current === key) failed(e);
    } finally {
      if (shownKey.current === key) setLoading(false);
    }
  }

  /** Every party of this list, not only the rows read so far. */
  async function build(all: boolean): Promise<ReportFile> {
    const parties = await readAll((cursor) => pageParties(companyID, mod, { ...query, limit: 500, cursor }));
    const name = company?.Name ?? 'Citus';
    const today = todayStr();
    const about = [t('report.asOfText').replace('{d}', today), status && t(`party.st.${status}`), currency, query.q && `“${query.q}”`];
    return { name: `${name}-${title}-${today}`, sheet: { heading: [name, title, about.filter(Boolean).join(' · ')], ...partyListTable(parties, all, { mod, t, m }) } };
  }

  // Old links: the form was on this page.
  const create = `${partyPath(companyID, mod, 'new')}?new=party`;
  if (params.get('new') === 'party') return <Navigate to={create} replace />;

  const canPost = !!company && company.Role !== 'viewer';
  const base = company?.BaseCurrency ?? '';
  const codes = [base, ...(company?.AllowedCurrencies ?? []).filter((c) => c !== base)];
  const rows = page?.items ?? [];
  const filtered = !!(q || status || currency);
  const clear = () => {
    box.set('');
    patch({ q: '', status: '', cur: '' });
  };
  const head = (label: string, by: string, num = false) =>
    <SortHead label={label} by={by} num={num} sort={sort} onSort={(s) => patch({ sort: s })} />;

  return (
    <div className="page">
      <main className="content">
        <header className="page-head">
          <h1>{title}</h1>
          <div className="grow" />
          <ReportActions disabled={!company || !rows.length} build={build} onError={setExportError} />
          {canPost && <Link className="btn-primary-link" to={create}><Plus size={16} /> {t(`party.new.${kind}`)}</Link>}
        </header>

        <div className="report-tabs" role="group" aria-label={t('doc.status')}>
          {STATUSES.map((s) => (
            <button key={s} type="button" aria-pressed={status === s} className={`pill ${status === s ? 'active' : ''}`} onClick={() => patch({ status: s })}>
              {t(`party.st.${s || 'all'}` as TKey)}{page && ` (${page.status_counts[s || 'all'] ?? 0})`}
            </button>
          ))}
        </div>

        <ActionError text={error || exportError} />

        <section className="card ar-list">
          <div className="pty-tools">
            <SearchBox box={box} placeholder={t('party.searchPh')} />
            {codes.length > 1 && (
              <Select value={currency} onChange={(v) => patch({ cur: v })} ariaLabel={t('party.currency')}
                options={[{ value: '', label: t('party.allCurrencies') }, ...codes.map((c) => ({ value: c, label: c }))]} />
            )}
            {filtered && <button type="button" className="ghost" onClick={clear}>{t('journal.clear')}</button>}
            {page && <span className="muted small">{t('party.count').replace('{n}', String(page.total_count))}</span>}
          </div>
          <table className={`report journal pty-table${loading && rows.length ? ' stale' : ''}`}>
            <thead>
              <tr>
                {head(t('party.name'), 'party')}
                <th>{t('party.contact')}</th>
                <th>{t('party.phone')}</th>
                <th>{t('party.email')}</th>
                <th>{t('party.terms')}</th>
                {head(t(mod === 'ar' ? 'party.balance.ar' : 'party.balance.ap'), 'balance', true)}
                {head(t('party.overdue'), 'overdue', true)}
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <EmptyRow cols={7} loading={loading || (!page && !error)} onClear={filtered ? clear : undefined} title={t(`party.none.${kind}`)}
                  action={canPost ? { label: t(`party.new.${kind}`), onClick: () => navigate(create) } : undefined} />
              )}
              {rows.map((p) => {
                const to = partyPath(companyID, mod, p.id);
                const state = { back: search };
                const all = [p, ...p.others];
                return (
                  <tr key={p.id} className={`clickable${p.is_active ? '' : ' muted'}`} onClick={() => navigate(to, { state })}>
                    <td>
                      <Link to={to} state={state} onClick={(e) => e.stopPropagation()}>{p.name}</Link>
                      {p.type === 'both' && <> <Badge tone="neutral">{t('party.both')}</Badge></>}
                      {!p.is_active && <> <Badge tone="neutral">{t('status.inactive')}</Badge></>}
                    </td>
                    <td>{p.contact_name}</td>
                    <td className="nowrap">{p.phone}</td>
                    <td className="pty-mail" title={p.email}>{p.email}</td>
                    <td className="nowrap">{p.payment_terms_days === null ? '' : t('party.days').replace('{n}', String(p.payment_terms_days))}</td>
                    <td className="num nowrap"><b><Amounts of={all.map((x) => ({ currency: x.currency, amount: x.balance }))} base={base} /></b></td>
                    <td className="num nowrap ar-late"><Amounts of={all.map((x) => ({ currency: x.currency, amount: x.overdue }))} base={base} hide /></td>
                  </tr>
                );
              })}
            </tbody>
            {rows.length > 0 && (
              <tfoot>
                {page!.totals.map((x) => (
                  <tr key={x.currency} className="report-total">
                    <td colSpan={5}>{t('common.total')} ({x.currency})</td>
                    <td className="num"><Amounts of={[{ currency: x.currency, amount: x.balance }]} base={x.currency} /></td>
                    <td className="num"><Amounts of={[{ currency: x.currency, amount: x.overdue }]} base={x.currency} /></td>
                  </tr>
                ))}
              </tfoot>
            )}
          </table>
          {page?.next_cursor && (
            <button type="button" className="ghost" disabled={loading} onClick={more}>{t('journal.more')} ({rows.length}/{page.total_count})</button>
          )}
        </section>
      </main>
    </div>
  );
}
