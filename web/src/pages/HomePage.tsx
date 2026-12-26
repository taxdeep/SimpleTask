import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { myCompanies } from '../lib/api';
import { useLang } from '../lib/i18n';
import type { Company } from '../lib/types';
import { Badge } from '../ui';
import ActionError from '../components/ActionError';

const ROLE_KEY: Record<string, 'role.owner' | 'role.admin' | 'role.accountant' | 'role.viewer' | 'role.sysadmin'> = {
  owner: 'role.owner',
  admin: 'role.admin',
  accountant: 'role.accountant',
  viewer: 'role.viewer',
  sysadmin: 'role.sysadmin',
};

/**
 * HomePage — the landing page after login.
 *
 * Shows the books the current user may open (myCompanies already scopes the
 * list by role: members see only their companies, sysadmins see all). A
 * system-administration entry is rendered ONLY for sysadmins — regular users
 * never see it at all.
 */
export default function HomePage({ isSysadmin = false }: { isSysadmin?: boolean }) {
  const { t } = useLang();
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  // Sysadmins can switch between "My books" (companies they are a member of)
  // and "All books". Regular users are always scoped to their own by the API.
  const [scope, setScope] = useState<'mine' | 'all'>('mine');

  useEffect(() => {
    setLoading(true);
    setError('');
    myCompanies(isSysadmin && scope === 'all' ? undefined : 'mine')
      .then((r) => setCompanies(r.companies ?? []))
      .catch((e) => setError(e instanceof Error ? e.message : t('common.loadFailed')))
      .finally(() => setLoading(false));
  }, [isSysadmin, scope]);

  return (
    <div className="page">
      <main className="content">
        <div className="home-hero">
          <h1 className="dash-greeting">{t('home.greeting')}</h1>
          <p className="muted">{t('home.subtitle')}</p>
        </div>

        <section className="home-books">
          <div className="home-section-head">
            <h2>{scope === 'all' ? t('home.booksAll') : t('home.books')}</h2>
            {isSysadmin && (
              <div className="scope-tabs" role="tablist">
                <button
                  type="button"
                  role="tab"
                  aria-selected={scope === 'mine'}
                  className={scope === 'mine' ? 'pill active' : 'pill'}
                  onClick={() => setScope('mine')}
                >
                  {t('home.books')}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={scope === 'all'}
                  className={scope === 'all' ? 'pill active' : 'pill'}
                  onClick={() => setScope('all')}
                >
                  {t('home.booksAll')}
                </button>
              </div>
            )}
          </div>
          {loading && <p className="muted">{t('common.loading')}</p>}
          <ActionError text={error} />
          {!loading && !error && companies.length === 0 && (
            <p className="muted">
              {t('co.empty')}。{t('co.memberHint')}
            </p>
          )}
          <div className="company-grid">
            {companies.map((c) => (
              <Link key={c.ID} to={`/c/${c.ID}`} className="card company-card">
                <strong>{c.Name}</strong>
                <span className="muted">{c.BaseCurrency} · {c.Locale}</span>
                {c.Role && (
                  <Badge tone={c.Role === 'sysadmin' ? 'info' : 'success'}>
                    {ROLE_KEY[c.Role] ? t(ROLE_KEY[c.Role]) : c.Role}
                  </Badge>
                )}
              </Link>
            ))}
          </div>
        </section>

        {/* sysadmin-only entry: completely hidden for regular users */}
        {isSysadmin && (
          <section>
            <h2>{t('home.admin')}</h2>
            <Link to="/admin" className="card home-admin-card">
              <span className="home-admin-icon">⚙️</span>
              <span className="home-admin-text">
                <strong>{t('home.admin')}</strong>
                <span className="muted">{t('home.adminDesc')}</span>
              </span>
              <span className="home-admin-cta">{t('home.adminOpen')}</span>
            </Link>
          </section>
        )}
      </main>
    </div>
  );
}
