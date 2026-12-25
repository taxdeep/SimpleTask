import { ReactNode, useEffect, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { useLang } from '../lib/i18n';
import { logout } from '../lib/api';
import type { Company } from '../lib/types';
import GlobalSearch from './GlobalSearch';
import CompanySwitcher from './CompanySwitcher';
import CreateMenu from './CreateMenu';
import { useCreateFocus } from '../lib/createIntent';
import {
  BarChart3, Banknote, BookOpen, Building2, ChevronDown, ChevronRight, FileText, Landmark,
  LayoutDashboard, Library, Receipt, Settings, type LucideIcon,
} from 'lucide-react';

/**
 * AppShell — the two-column layout:
 *   left: the name and version, "＋ New" and the menu
 *   right: top toolbar (search + language switcher) + content area
 *
 * The right content area itself is split top/bottom by the consumer (e.g. the
 * dashboard shows "at a glance" cards on top and reports below).
 */
export default function AppShell({
  children,
  company,
  isSysadmin,
  onLanguageChange,
}: {
  children: ReactNode;
  company?: Company;
  isSysadmin?: boolean;
  onLanguageChange?: (lang: 'zh' | 'en') => void;
}) {
  const { t, lang, setLang } = useLang();
  const location = useLocation();
  const { companyID } = useParams();

  const base = companyID ? `/c/${companyID}` : '';
  // "＋ New" for members who may enter transactions (not viewers); it opens
  // pages with ?new=<form>, which this brings into view.
  useCreateFocus();
  const canCreate = !!companyID && !!company?.Role && company.Role !== 'viewer';
  // Payroll is confidential: the server only serves it to admins and up.
  const seesPayroll = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');

  type NavItem = { to: string; key: string; icon?: LucideIcon; show?: boolean };
  type NavGroup = { id: string; key: string; icon: LucideIcon; items: NavItem[]; open?: boolean };
  // The rail (docs/ui-design 03 §2, BL-00 §3): single links and collapsible
  // groups. Bank is a group of its own (accounts, reconcile, transfers).
  const tree: (NavItem | NavGroup)[] = companyID ? [
    { to: base, key: 'nav.home', icon: LayoutDashboard },
    { id: 'ar', key: 'nav.group.ar', icon: FileText, items: [
      { to: `${base}/ar`, key: 'nav.ar' },
      { to: `${base}/customers`, key: 'nav.customers' },
    ] },
    { id: 'ap', key: 'nav.group.ap', icon: Receipt, items: [
      { to: `${base}/ap`, key: 'nav.ap' },
      { to: `${base}/vendors`, key: 'nav.vendors' },
    ] },
    { id: 'bank', key: 'nav.bank', icon: Landmark, items: [
      { to: `${base}/bank`, key: 'nav.bankAccounts' },
      { to: `${base}/reconcile`, key: 'nav.reconcile' },
      { to: `${base}/bank/transfer`, key: 'nav.transfer' },
      { to: `${base}/cheques`, key: 'nav.cheques' },
      { to: `${base}/intake`, key: 'nav.intake' },
    ] },
    { id: 'accounting', key: 'nav.group.accounting', icon: BookOpen, open: true, items: [
      { to: `${base}/entries`, key: 'nav.entries' },
      { to: `${base}/chart`, key: 'nav.chart' },
      { to: `${base}/periods`, key: 'nav.periods' },
      { to: `${base}/tax`, key: 'nav.tax' },
      { to: `${base}/rates`, key: 'nav.rates' },
      { to: `${base}/revaluation`, key: 'nav.revaluation' },
    ] },
    { to: `${base}/reports`, key: 'nav.reports', icon: BarChart3 },
    { to: `${base}/payroll`, key: 'nav.payroll', icon: Banknote, show: seesPayroll },
    { id: 'settings', key: 'nav.group.settings', icon: Building2, items: [
      { to: `${base}/profile`, key: 'nav.profile' },
      { to: `${base}/numbering`, key: 'nav.numbering' },
      { to: `${base}/members`, key: 'nav.members' },
      { to: `${base}/ai`, key: 'nav.ai' },
    ] },
  ] : [
    { to: '/', key: 'nav.root', icon: LayoutDashboard },
  ];
  const isGroup = (n: NavItem | NavGroup): n is NavGroup => 'items' in n;
  const visible = (n: NavItem) => n.show !== false;
  const shown = tree
    .map((n) => (isGroup(n) ? { ...n, items: n.items.filter(visible) } : n))
    .filter((n) => (isGroup(n) ? n.items.length > 0 : visible(n)));
  // The flat page list, for the global search.
  const nav = [
    ...shown.flatMap((n) => (isGroup(n) ? n.items : [n])),
    ...(isSysadmin ? [{ to: '/admin', key: 'nav.admin' }] : []),
  ].map((n) => ({ to: n.to, key: n.key, icon: '' }));

  // Group expansion, remembered (UI-BL-013: localStorage
  // 'citus.ui.rail.groups', { "ar": true, … }); the current page's group is
  // always open.
  const [groups, setGroups] = useState<Record<string, boolean>>(() => {
    try {
      return JSON.parse(localStorage.getItem('citus.ui.rail.groups') ?? '{}') as Record<string, boolean>;
    } catch {
      return {};
    }
  });
  const toggle = (id: string, now: boolean) => setGroups((g) => {
    const n = { ...g, [id]: !now };
    localStorage.setItem('citus.ui.rail.groups', JSON.stringify(n));
    return n;
  });

  // Every nav item is an exact route, so highlight it only on an exact match.
  // (Home is /c/:id, which must NOT light up on /c/:id/ar.)
  // The running server's version (GET /api/version), shown beside the name.
  const [version, setVersion] = useState('');
  useEffect(() => {
    fetch('/api/version')
      .then((r) => (r.ok ? r.json() : null))
      .then((v) => v && typeof v.version === 'string' && setVersion(v.version))
      .catch(() => {});
  }, []);

  const active = (to: string) => !!to && (location.pathname === to || (/\/(entries|ar|ap|numbering|intake)$/.test(to) && location.pathname.startsWith(`${to}/`)));

  return (
    <div className="shell">
      {/* ── Left: vertical icon rail ─────────────────────────────────────── */}
      <nav className="shell-rail">
        <div className="shell-rail-brand">
          Citus
          {version && <span className="shell-rail-version" title={`${t('shell.version')} ${version}`}>v{version}</span>}
        </div>
        {canCreate && <CreateMenu companyID={companyID!} role={company?.Role ?? ''} />}
        <div className="shell-rail-nav">
        {shown.map((n) => {
          if (!isGroup(n)) {
            const Icon = n.icon!;
            return (
              <Link key={n.to} to={n.to} className={`shell-rail-item ${active(n.to) ? 'active' : ''}`} title={t(n.key as any)}>
                <Icon className="shell-rail-icon" size={16} strokeWidth={1.5} aria-hidden />
                <span className="shell-rail-label">{t(n.key as any)}</span>
              </Link>
            );
          }
          const Icon = n.icon;
          const here = n.items.some((c) => active(c.to));
          const expanded = here || (groups[n.id] ?? !!n.open);
          return (
            <div key={n.id} className={`shell-rail-group ${here ? 'here' : ''}`}>
              <button
                type="button"
                className="shell-rail-item shell-rail-head"
                aria-expanded={expanded}
                disabled={here}
                onClick={() => toggle(n.id, expanded)}
                onKeyDown={(e) => {
                  if (here) return;
                  if (e.key === 'ArrowRight' && !expanded) toggle(n.id, false);
                  if (e.key === 'ArrowLeft' && expanded) toggle(n.id, true);
                }}
                title={t(n.key as any)}
              >
                <Icon className="shell-rail-icon" size={16} strokeWidth={1.5} aria-hidden />
                <span className="shell-rail-label">{t(n.key as any)}</span>
                {!here && (expanded
                  ? <ChevronDown className="shell-rail-caret" size={12} aria-hidden />
                  : <ChevronRight className="shell-rail-caret" size={12} aria-hidden />)}
              </button>
              {expanded && n.items.map((c) => (
                <Link key={c.to} to={c.to} className={`shell-rail-item sub ${active(c.to) ? 'active' : ''}`} title={t(c.key as any)}>
                  <span className="shell-rail-label">{t(c.key as any)}</span>
                </Link>
              ))}
            </div>
          );
        })}
        </div>
        <div className="shell-rail-spacer" />
        <Link to="/companies" className={`shell-rail-item ${active('/companies') ? 'active' : ''}`} title={t('nav.companies')}>
          <Library className="shell-rail-icon" size={16} strokeWidth={1.5} aria-hidden />
          <span className="shell-rail-label">{t('nav.companies')}</span>
        </Link>
        {isSysadmin && (
          <Link to="/admin" className={`shell-rail-item ${active('/admin') ? 'active' : ''}`} title={t('nav.admin')}>
            <Settings className="shell-rail-icon" size={16} strokeWidth={1.5} aria-hidden />
            <span className="shell-rail-label">{t('nav.admin')}</span>
          </Link>
        )}
      </nav>

      {/* ── Right: top toolbar + content ─────────────────────────────────── */}
      <div className="shell-main">
        <header className="shell-toolbar">
          <CompanySwitcher companyID={companyID} name={company?.Name} />
          <div className="shell-search">
            <GlobalSearch
              companyID={companyID}
              pages={[...nav, { to: '/companies', key: 'nav.companies', icon: '📚' }]}
            />
          </div>
          <div className="shell-tools">
            <div className="lang-switch" title={t('common.language')}>
              <button
                className={lang === 'zh' ? 'active' : ''}
                onClick={() => { setLang('zh'); onLanguageChange?.('zh'); }}
              >中</button>
              <button
                className={lang === 'en' ? 'active' : ''}
                onClick={() => { setLang('en'); onLanguageChange?.('en'); }}
              >EN</button>
            </div>
            <button
              className="toolbar-link"
              onClick={async () => { await logout(); window.location.href = '/'; }}
            >{t('top.logout')}</button>
          </div>
        </header>

        <main className="shell-content">{children}</main>
      </div>
    </div>
  );
}
