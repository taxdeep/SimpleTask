import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, FileText, Plus } from 'lucide-react';
import ActionError from '../components/ActionError';
import Amounts from '../components/party/Amounts';
import PartyActivity from '../components/party/PartyActivity';
import PartyForm from '../components/party/PartyForm';
import PartyOpen from '../components/party/PartyOpen';
import ReportActions, { type ReportFile } from '../components/ReportActions';
import { KINDS, newPath, openDocs, pageDocs, useDocText, type DocKind, type Mod } from '../lib/docs';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import { useLatest } from '../lib/latest';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { sortActivity, type PartyDoc } from '../lib/partyActivity';
import { getParty, PARTY_KIND, partyPath, partySummary, type PartySummary } from '../lib/parties';
import { activityTable, openTable } from '../lib/partyExport';
import { readAll } from '../lib/readAll';
import { useRefreshOnFocus } from '../lib/refresh';
import type { Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { useUrlText } from '../lib/useUrlText';
import { Badge, Button, Menu, MessageBar, Tabs } from '../ui';

const TABS = ['activity', 'open', 'profile'] as const;
type Tab = (typeof TABS)[number];

/** One customer or vendor: what is owed, everything that happened, what is open, and the profile. */
export default function PartyPage({ mod }: { mod: Mod }) {
  const { partyID = '' } = useParams();
  return <Page key={partyID} mod={mod} partyID={partyID} />;
}

function Page({ mod, partyID }: { mod: Mod; partyID: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const location = useLocation();
  const { company } = useCompany(companyID);
  const [params, setParams] = useSearchParams();
  const tab: Tab = TABS.find((x) => x === params.get('tab')) ?? 'activity';
  const kind = KINDS.find((k) => k === params.get('type')) ?? '';
  const late = params.get('late') === '1';
  const box = useUrlText();

  const [party, setParty] = useState<Party | null>(null);
  const [sum, setSum] = useState<PartySummary | null>(null);
  const [activity, setActivity] = useState<{ rows: PartyDoc[]; more: boolean } | null>(null);
  const [open, setOpen] = useState<PartyDoc[] | null>(null);
  const [error, setError] = useState('');
  const [exportError, setExportError] = useState('');

  const latest = useLatest();
  const load = useCallback(async () => {
    const live = latest();
    try {
      const all = (st: string) => Promise.all(KINDS.map((k) => pageDocs(companyID, mod, k, { limit: 500, party: partyID, sort: '-date', status: k === 'docs' ? '' : st })));
      const asked = getParty(companyID, partyID);
      const [p, s, pages, due] = await Promise.all([
        asked, partySummary(companyID, mod, partyID), all(''), openDocs(companyID, mod, partyID),
      ]).catch(async (e) => {
        // No such party says so, whichever answer came first.
        await asked;
        throw e;
      });
      // Loose payments and credits may be older than the latest 500.
      const loose = pages.some((x, i) => i > 0 && x.next_cursor) ? await all('unallocated') : pages;
      if (!live()) return;
      const of = (i: number, list: typeof pages) => list[i].items.map((r) => ({ ...r, kind: KINDS[i] }));
      setParty(p);
      setSum(s);
      setActivity({ rows: sortActivity(KINDS.flatMap((_, i) => of(i, pages))), more: pages.some((x) => x.next_cursor) });
      setOpen([
        ...due.map((r) => ({ ...r, kind: 'docs' as DocKind })).sort((a, b) => (a.due_date || '9').localeCompare(b.due_date || '9') || a.date.localeCompare(b.date)),
        ...KINDS.flatMap((k, i) => (k === 'docs' ? [] : of(i, loose).filter((r) => r.status !== 'void' && toUnits(r.left) > 0n))),
      ]);
      setError('');
    } catch (e) {
      if (live()) setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, mod, partyID]);
  useEffect(() => { load(); }, [load]);
  // Back after a while: somebody may have posted or paid.
  useRefreshOnFocus(load);

  usePageTitle(party?.name, company?.Name);

  /** Another tab, or a filter of this one; the way back to the list stays. */
  function show(to: Tab, p: Record<string, string> = {}) {
    const next = new URLSearchParams();
    if (to !== 'activity') next.set('tab', to);
    for (const [k, v] of Object.entries(p)) if (v) next.set(k, v);
    setParams(next, { replace: true, state: location.state });
  }

  /** The tab as it is filtered, to print or export; transactions with the older ones the page does not list. */
  async function build(all: boolean): Promise<ReportFile> {
    const text = { mod, t, m };
    const today = todayStr();
    const name = company?.Name ?? 'Citus';
    const what = `${party?.name ?? ''} · ${t(tab === 'open' ? 'party.tab.open' : 'party.tab.activity')}`;
    let table;
    let filters: string[];
    if (tab === 'open') {
      table = openTable(open ?? [], late, today, all, text);
      filters = late ? [t('party.lateOnly')] : [];
    } else {
      const docs = activity?.more
        ? sortActivity((await Promise.all(KINDS.map(async (k) => (await readAll((cursor) => pageDocs(companyID, mod, k, { limit: 500, party: partyID, sort: '-date', cursor })))
          .map((r) => ({ ...r, kind: k }))))).flat())
        : activity?.rows ?? [];
      const q = box.text.trim();
      table = activityTable(docs, kind, q, all, text);
      filters = [kind && m(`tab.${kind}`), q && `“${q}”`].filter(Boolean);
    }
    return { name: `${name}-${what.replace(' · ', '-')}-${today}`, sheet: { heading: [name, what, [t('report.asOfText').replace('{d}', today), ...filters].join(' · ')], ...table } };
  }
  const tools = (rows: PartyDoc[] | null | undefined) => <ReportActions disabled={!company || !rows?.length} build={build} onError={setExportError} />;

  const list = partyPath(companyID, mod);
  const back = (location.state as { back?: string } | null)?.back ?? '';
  const base = company?.BaseCurrency ?? '';
  const canPost = !!company && company.Role !== 'viewer';
  const canAdd = canPost && !!party?.is_active;
  const own = sum?.currency ?? '';

  const amounts = (one: string, of: (x: { balance: string; overdue: string }) => string) =>
    <Amounts of={[{ currency: own, amount: one }, ...(sum?.others ?? []).map((x) => ({ currency: x.currency, amount: of(x) }))]} />;
  const isLate = !!sum && [sum, ...sum.others].some((x) => toUnits(x.overdue) > 0n);
  const over = toUnits(sum?.available_credit) < 0n;
  const stat = (label: string, value: ReactNode, onClick?: () => void, tone = '') => {
    const body = <><span className="ar-stat-label">{label}</span><span className="ar-stat-amount">{value}</span></>;
    return onClick
      ? <button type="button" className={`card ar-stat ${tone}`} onClick={onClick}>{body}</button>
      : <div className={`card ar-stat ${tone}`}>{body}</div>;
  };
  const facts = party && [
    party.contact_name, party.phone, party.email && <a href={`mailto:${party.email}`}>{party.email}</a>,
    party.payment_terms_days != null && `${t('party.terms')} ${t('party.days').replace('{n}', String(party.payment_terms_days))}`,
  ].filter(Boolean);

  return (
    <div className="page">
      <main className="content pty-page">
        <header className="page-head">
          <Link className="ghost back-link" to={`${list}${back}`}><ArrowLeft size={14} /> {t(mod === 'ar' ? 'nav.customers' : 'nav.vendors')}</Link>
          {party && <h1 className="pty-name" title={party.name}>{party.name}</h1>}
          {party?.type === 'both' && <Badge tone="neutral">{t('party.both')}</Badge>}
          {party && !party.is_active && <Badge tone="neutral">{t('status.inactive')}</Badge>}
          <div className="grow" />
          {mod === 'ar' && party && (
            <Button icon={FileText} onClick={() => navigate(`/c/${companyID}/ar/statements?party=${partyID}`)}>{t('cst.one')}</Button>
          )}
          {canAdd && (
            <Menu align="end" trigger={<Button variant="primary" icon={Plus}>{t('create.button')}</Button>}
              items={KINDS.map((k) => ({ id: k, label: m(`new.${k}`), onSelect: () => navigate(`${newPath(companyID, mod, k)}&party=${partyID}`) }))} />
          )}
        </header>

        <ActionError text={error || exportError} />
        {!party && !error && <p className="muted">{t('common.loading')}</p>}
        {party && sum && (
          <>
            {!!facts?.length && <p className="pty-facts">{facts.map((x, i) => <span key={i}>{x}</span>)}</p>}
            {!party.is_active && <div className="notice-gap"><MessageBar tone="info">{t(`party.offNote.${PARTY_KIND[mod]}`)}</MessageBar></div>}
            <div className="ar-stats pty-stats">
              {stat(t(mod === 'ar' ? 'party.balance.ar' : 'party.balance.ap'), amounts(sum.balance, (x) => x.balance), () => show('open'))}
              {stat(t('party.overdue'), amounts(sum.overdue, (x) => x.overdue), () => show('open', { late: '1' }), isLate ? 'late' : '')}
              {stat(t(mod === 'ar' ? 'party.unapplied.ar' : 'party.unapplied.ap'), <Amounts of={[{ currency: own, amount: sum.unallocated }]} />, () => show('open'))}
              {mod === 'ar' && stat(
                sum.credit_limit === null ? t('party.limit') : t('party.available').replace('{x}', fmtUnits(toUnits(sum.credit_limit))),
                sum.credit_limit === null ? t('party.noLimit') : <Amounts of={[{ currency: own, amount: sum.available_credit ?? '0' }]} />,
                () => show('profile'), over ? 'late' : '',
              )}
              {stat(t(mod === 'ar' ? 'party.ytd.ar' : 'party.ytd.ap'), <Amounts of={[{ currency: own, amount: sum.ytd_sales }]} />, () => show('activity', { type: 'docs' }))}
              {stat(t(mod === 'ar' ? 'party.last.ar' : 'party.last.ap'), sum.last_payment_date ?? '—')}
            </div>
            <Tabs ariaLabel={party.name} value={tab} onChange={(id) => id !== tab && show(id as Tab)} tabs={[
              { id: 'activity', label: t('party.tab.activity') },
              { id: 'open', label: t('party.tab.open'), count: open?.length },
              { id: 'profile', label: t('party.tab.profile') },
            ]} />
            <div id={`ui-tabpanel-${tab}`} role="tabpanel" aria-labelledby={`ui-tab-${tab}`} className="pty-panel">
              {tab === 'activity' && (
                <PartyActivity companyID={companyID} mod={mod} party={partyID} rows={activity?.rows ?? null} more={!!activity?.more} box={box}
                  kind={kind} onKind={(k) => show('activity', { type: k, q: box.text })} base={base} canPost={canAdd} tools={tools(activity?.rows)} />
              )}
              {tab === 'open' && (
                <PartyOpen companyID={companyID} mod={mod} party={partyID} rows={open} base={base} canPost={canAdd}
                  late={late} onLate={(on) => show('open', { late: on ? '1' : '' })} tools={tools(open)} />
              )}
              {tab === 'profile' && (
                <PartyForm companyID={companyID} mod={mod} party={party} readOnly={!canPost}
                  balance={[sum, ...sum.others].filter((x) => toUnits(x.balance) !== 0n).map((x) => `${fmtUnits(toUnits(x.balance))} ${x.currency}`).join(', ')}
                  onSaved={(p) => { setParty(p); load(); }} />
              )}
            </div>
          </>
        )}
      </main>
    </div>
  );
}
