import { ReactNode, useEffect, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { useLang } from '../lib/i18n';
import { logout } from '../lib/api';
import type { Company } from '../lib/types';
import GlobalSearch from './GlobalSearch';

/**
 * AppShell — the two-column layout:
 *   left: vertical icon rail + text nav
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
  // Payroll is confidential: the server only serves it to admins and up.
  const seesPayroll = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');

  const nav = [
    { to: '/', key: 'nav.root', icon: '🏠', show: !companyID },
    { to: base, key: 'nav.home', icon: '🏠', show: !!companyID },
    { to: `${base}/entries`, key: 'nav.entries', icon: '📒', show: !!companyID },
    { to: `${base}/ar`, key: 'nav.ar', icon: '🧾', show: !!companyID },
    { to: `${base}/ap`, key: 'nav.ap', icon: '📄', show: !!companyID },
    { to: `${base}/customers`, key: 'nav.customers', icon: '🤝', show: !!companyID },
    { to: `${base}/vendors`, key: 'nav.vendors', icon: '🏭', show: !!companyID },
    { to: `${base}/bank`, key: 'nav.bank', icon: '🏦', show: !!companyID },
    { to: `${base}/reconcile`, key: 'nav.reconcile', icon: '✅', show: !!companyID },
    { to: `${base}/payroll`, key: 'nav.payroll', icon: '💵', show: !!companyID && seesPayroll },
    { to: `${base}/chart`, key: 'nav.chart', icon: '📊', show: !!companyID },
    { to: `${base}/reports`, key: 'nav.reports', icon: '📈', show: !!companyID },
    { to: `${base}/periods`, key: 'nav.periods', icon: '🗓️', show: !!companyID },
    { to: `${base}/tax`, key: 'nav.tax', icon: '🧮', show: !!companyID },
    { to: `${base}/members`, key: 'nav.members', icon: '👥', show: !!companyID },
    { to: `${base}/profile`, key: 'nav.profile', icon: '🏢', show: !!companyID },
    { to: '/admin', key: 'nav.admin', icon: '⚙️', show: !!isSysadmin },
  ].filter((n) => n.show);

  // Every nav item is an exact route, so highlight it only on an exact match.
  // (Home is /c/:id, which must NOT light up on /c/:id/ar.)
  // The running server's version (GET /api/version), shown under the rail.
  const [version, setVersion] = useState('');
  useEffect(() => {
    fetch('/api/version')
      .then((r) => (r.ok ? r.json() : null))
      .then((v) => v && typeof v.version === 'string' && setVersion(v.version))
      .catch(() => {});
  }, []);

  const active = (to: string) => !!to && location.pathname === to;

  return (
    <div className="shell">
      {/* ── Left: vertical icon rail ─────────────────────────────────────── */}
      <nav className="shell-rail">
        <div className="shell-rail-logo" title={company?.Name || 'Citus'}>C</div>
        {nav.map((n) => (
          <Link
            key={n.to}
            to={n.to}
            className={`shell-rail-item ${active(n.to) ? 'active' : ''}`}
            title={t(n.key as any)}
          >
            <span className="shell-rail-icon">{n.icon}</span>
            <span className="shell-rail-label">{t(n.key as any)}</span>
          </Link>
        ))}
        <div className="shell-rail-spacer" />
        <Link to="/companies" className="shell-rail-item" title={t('nav.companies')}>
          <span className="shell-rail-icon">📚</span>
          <span className="shell-rail-label">{t('nav.companies')}</span>
        </Link>
        {version && (
          <div className="shell-rail-version" title={`Citus ${t('shell.version')} ${version}`}>v{version}</div>
        )}
      </nav>

      {/* ── Right: top toolbar + content ─────────────────────────────────── */}
      <div className="shell-main">
        <header className="shell-toolbar">
          <div className="shell-brand">{company?.Name || t('nav.companies')}</div>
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
            {company && (
              <Link to={`/c/${company.ID}/members`} className="toolbar-link">{t('nav.members')}</Link>
            )}
            {isSysadmin && <Link to="/admin" className="toolbar-link">{t('nav.admin')}</Link>}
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
