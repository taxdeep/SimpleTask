import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  AlertCircle,
  BarChart3,
  BookOpen,
  Building2,
  ChevronDown,
  ChevronRight,
  Clock,
  Landmark,
  Receipt,
  Search,
  Star,
  Users,
  Wallet,
  X,
  type LucideIcon,
} from 'lucide-react';
import { balanceSheetAsOf, listAPBills, listARInvoices, profitLoss } from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { todayStr } from '../lib/fiscalYear';
import { presetRange } from '../lib/reportPeriods';
import {
  REPORTS,
  SECTIONS,
  descKey,
  noteOpened,
  readFavourites,
  readRecent,
  sectionKey,
  titleKey,
  writeFavourites,
  type ReportDef,
  type ReportSection,
} from '../lib/reportCatalog';
import type { Company, StatementNode } from '../lib/types';

const SECTION_ICON: Record<ReportSection, LucideIcon> = {
  overview: BarChart3,
  accounting: BookOpen,
  receivable: Users,
  payable: Building2,
  tax: Receipt,
  banking: Landmark,
  payroll: Wallet,
};

const COLLAPSED_KEY = 'citus.reports.collapsed';

/** First amount of the node with this key (a section's total, a line's amount); 0 when absent. */
function amountOf(rows: StatementNode[] | undefined, key: string): bigint {
  const find = (nodes: StatementNode[] | undefined): StatementNode | undefined => {
    for (const n of nodes ?? []) {
      if (n.key === key) return n;
      const inner = find(n.children);
      if (inner) return inner;
    }
    return undefined;
  };
  const n = find(rows);
  return n ? toUnits((n.total ?? n.amounts ?? [])[0]) : 0n;
}

interface Kpis {
  cash?: bigint;
  netIncome?: bigint;
  receivable?: bigint;
  payable?: bigint;
  arOverdue?: number;
  apOverdue?: number;
}

/**
 * The reports home, after QuickBooks Online's "Reports": key figures on top,
 * then favourites, recently viewed and every report by section, with a
 * search over all of them ("/" to focus, Enter opens the first match).
 * Favourites, recents and collapsed sections are kept in the browser.
 */
export default function ReportsHome({ companyID, company, loaded }: { companyID: string; company?: Company; loaded: boolean }) {
  const { t } = useLang();
  const navigate = useNavigate();
  const today = todayStr();
  const base = `/c/${companyID}`;
  const admin = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');
  const reports = useMemo(() => REPORTS.filter((r) => !r.admin || admin), [admin]);
  const byId = useMemo(() => new Map(reports.map((r) => [r.id, r])), [reports]);

  const [query, setQuery] = useState('');
  const [fav, setFav] = useState<string[]>(() => readFavourites(companyID));
  const [recent] = useState<string[]>(() => readRecent(companyID));
  const [collapsed, setCollapsed] = useState<Set<string>>(() => {
    try {
      return new Set(JSON.parse(localStorage.getItem(COLLAPSED_KEY) ?? '[]'));
    } catch {
      return new Set();
    }
  });
  const searchRef = useRef<HTMLInputElement>(null);

  // "/" jumps to the search box.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el?.closest?.('input, textarea, select, [contenteditable="true"]')) return;
      e.preventDefault();
      searchRef.current?.focus();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // ── Key figures ──
  const [kpi, setKpi] = useState<Kpis>({});
  useEffect(() => {
    if (!loaded) return;
    let alive = true;
    const set = (p: Kpis) => {
      if (alive) setKpi((k) => ({ ...k, ...p }));
    };
    const ytd = presetRange('this_year_to_date', today, company?.FiscalYearStart);
    profitLoss(companyID, [ytd], false)
      .then((s) => set({ netIncome: amountOf(s.rows, 'net_income') }))
      .catch(() => {});
    balanceSheetAsOf(companyID, [today], false)
      .then((s) => set({ cash: amountOf(s.rows, 'cash'), receivable: amountOf(s.rows, 'receivable'), payable: amountOf(s.rows, 'payable') }))
      .catch(() => {});
    const overdue = (l: { status: string; balance: string; due_date: string }[]) =>
      l.filter((d) => d.status !== 'void' && toUnits(d.balance) !== 0n && d.due_date && d.due_date < today).length;
    listARInvoices(companyID).then((l) => set({ arOverdue: overdue(l ?? []) })).catch(() => {});
    listAPBills(companyID).then((l) => set({ apOverdue: overdue(l ?? []) })).catch(() => {});
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, loaded]);

  // ── Search ──
  const text = (r: ReportDef) =>
    `${t(titleKey(r.id))} ${t(descKey(r.id))} ${t(sectionKey(r.section))} ${r.keywords ?? ''}`.toLowerCase();
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const matches = terms.length ? reports.filter((r) => terms.every((w) => text(r).includes(w))) : [];

  function onSearchKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Enter' && matches.length) {
      noteOpened(companyID, matches[0].id);
      navigate(`${base}${matches[0].to}`);
    }
    if (e.key === 'Escape') setQuery('');
  }

  function toggleFav(id: string) {
    setFav((f) => {
      const next = f.includes(id) ? f.filter((x) => x !== id) : [...f, id];
      writeFavourites(companyID, next);
      return next;
    });
  }
  function toggleSection(id: string) {
    setCollapsed((s) => {
      const n = new Set(s);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...n]));
      return n;
    });
  }

  const favReports = fav.map((id) => byId.get(id)).filter((r): r is ReportDef => !!r);
  const recentReports = recent.map((id) => byId.get(id)).filter((r): r is ReportDef => !!r);
  const cur = company?.BaseCurrency ?? '';

  /** One report in a list: icon, title and description, with its star. */
  const item = (r: ReportDef, keyPrefix: string) => {
    const starred = fav.includes(r.id);
    const Icon = SECTION_ICON[r.section];
    const starLabel = t(starred ? 'rpt.home.unstar' : 'rpt.home.star');
    return (
      <li key={keyPrefix + r.id} className="rh-item">
        <Link to={`${base}${r.to}`} className="rh-item-link" data-report={r.id} onClick={() => noteOpened(companyID, r.id)}>
          <Icon size={16} className="rh-item-icon" aria-hidden />
          <span className="rh-item-text">
            <span className="rh-item-title">{t(titleKey(r.id))}</span>
            <span className="rh-item-desc">{t(descKey(r.id))}</span>
          </span>
        </Link>
        <button
          className={`rh-star${starred ? ' on' : ''}`}
          onClick={() => toggleFav(r.id)}
          aria-pressed={starred}
          title={starLabel}
          aria-label={`${starLabel} · ${t(titleKey(r.id))}`}
        >
          <Star size={15} fill={starred ? 'currentColor' : 'none'} />
        </button>
      </li>
    );
  };

  const section = (id: string, title: string, Icon: LucideIcon, list: ReportDef[], empty?: string) => {
    const shut = collapsed.has(id);
    return (
      <section key={id} className="card rh-section" data-section={id}>
        <button className="rh-section-head" onClick={() => toggleSection(id)} aria-expanded={!shut}>
          {shut ? <ChevronRight size={16} /> : <ChevronDown size={16} />}
          <Icon size={16} className="rh-section-icon" aria-hidden />
          <span className="rh-section-title">{title}</span>
          <span className="rh-section-count">{list.length}</span>
        </button>
        {!shut &&
          (list.length ? (
            <ul className="rh-list">{list.map((r) => item(r, `${id}:`))}</ul>
          ) : (
            <p className="muted rh-empty">{empty}</p>
          ))}
      </section>
    );
  };

  const overdueText = (n?: number) =>
    n === undefined ? '' : n > 0 ? t('rpt.home.kpi.overdue').replace('{n}', String(n)) : t('rpt.home.kpi.noOverdue');

  const tiles: { key: string; label: TKey; value?: bigint; to: string; note: string; late?: boolean }[] = [
    { key: 'cash', label: 'rpt.home.kpi.cash', value: kpi.cash, to: '/reports?tab=balance', note: t('report.asOfText').replace('{d}', today) },
    { key: 'ni', label: 'rpt.home.kpi.netIncome', value: kpi.netIncome, to: '/reports?tab=income', note: t('report.preset.this_year_to_date') },
    { key: 'ar', label: 'rpt.home.kpi.ar', value: kpi.receivable, to: '/reports?tab=ar_aging', note: overdueText(kpi.arOverdue), late: !!kpi.arOverdue },
    { key: 'ap', label: 'rpt.home.kpi.ap', value: kpi.payable, to: '/reports?tab=ap_aging', note: overdueText(kpi.apOverdue), late: !!kpi.apOverdue },
  ];

  return (
    <div className="page">
      <main className="content reports-home">
        <header className="rh-head">
          <h1>{t('rpt.home.title')}</h1>
          <div className="rh-search">
            <Search size={15} className="rh-search-icon" aria-hidden />
            <input
              ref={searchRef}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={onSearchKey}
              placeholder={t('rpt.home.search')}
              aria-label={t('rpt.home.search')}
            />
            {query ? (
              <button className="rh-search-clear" onClick={() => setQuery('')} aria-label={t('rpt.home.clear')}>
                <X size={14} />
              </button>
            ) : (
              <kbd className="rh-kbd">/</kbd>
            )}
          </div>
        </header>

        <section className="rh-kpis" aria-label={t('rpt.home.kpi.title')}>
          {tiles.map((k) => (
            <Link key={k.key} to={`${base}${k.to}`} className="card rh-kpi" data-kpi={k.key}>
              <span className="rh-kpi-label">{t(k.label)}</span>
              <span className={`rh-kpi-value${k.value !== undefined && k.value < 0n ? ' neg' : ''}`}>
                {k.value === undefined ? '—' : fmtUnits(k.value)} <small>{cur}</small>
              </span>
              <span className={`rh-kpi-note${k.late ? ' late' : ''}`}>
                {k.late && <AlertCircle size={12} aria-hidden />}
                {k.note}
              </span>
            </Link>
          ))}
        </section>

        {terms.length > 0 ? (
          <section className="card rh-section rh-results">
            <div className="rh-section-head static">
              <Search size={16} className="rh-section-icon" aria-hidden />
              <span className="rh-section-title">{t('rpt.home.results')}</span>
              <span className="rh-section-count">{matches.length}</span>
            </div>
            {matches.length ? (
              <ul className="rh-list">{matches.map((r) => item(r, 'q:'))}</ul>
            ) : (
              <p className="muted rh-empty">{t('rpt.home.noMatch')}</p>
            )}
          </section>
        ) : (
          <>
            <div className={`rh-top${recentReports.length ? '' : ' single'}`}>
              {section('fav', t('rpt.home.fav'), Star, favReports, t('rpt.home.favEmpty'))}
              {recentReports.length > 0 && section('recent', t('rpt.home.recent'), Clock, recentReports)}
            </div>
            {SECTIONS.map((s) => {
              const list = reports.filter((r) => r.section === s);
              return list.length ? section(s, t(sectionKey(s)), SECTION_ICON[s], list) : null;
            })}
          </>
        )}
      </main>
    </div>
  );
}
