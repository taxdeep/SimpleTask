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

export default function CompanyPage({
  isSysadmin = false,
}: {
  isSysadmin?: boolean;
}) {
  const { t } = useLang();
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  // Sysadmins see all companies by default but can narrow to the ones they
  // are a member of; regular users are always scoped to their own.
  const [scope, setScope] = useState<'mine' | 'all'>(isSysadmin ? 'all' : 'mine');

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
        <div className="home-section-head">
          <h2>{scope === 'all' ? t('co.all') : t('co.my')}</h2>
          {isSysadmin && (
            <div className="scope-tabs" role="tablist">
              <button
                type="button"
                role="tab"
                aria-selected={scope === 'mine'}
                className={scope === 'mine' ? 'pill active' : 'pill'}
                onClick={() => setScope('mine')}
              >
                {t('co.my')}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={scope === 'all'}
                className={scope === 'all' ? 'pill active' : 'pill'}
                onClick={() => setScope('all')}
              >
                {t('co.all')}
              </button>
            </div>
          )}
        </div>
        {loading && <p className="muted">{t('common.loading')}</p>}
        <ActionError text={error} />
        {!loading && !error && companies.length === 0 && (
          <p className="muted">
            {t('co.empty')}。{scope === 'all' ? t('co.adminHint') : t('co.memberHint')}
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
      </main>
    </div>
  );
}
