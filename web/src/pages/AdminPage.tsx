import { FormEvent, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  createCompany,
  createUser,
  listUsers,
  myCompanies,
  setCompanyFiscalYearStart,
  setUserActive,
} from '../lib/api';
import type { AdminUser } from '../lib/api';
import { useLang } from '../lib/i18n';
import type { Company } from '../lib/types';
import { useUrlTab } from '../lib/urlTab';
import AISettings from '../components/admin/AISettings';
import Backups from '../components/admin/Backups';
import ServerStatus from '../components/admin/ServerStatus';
import { confirm } from '../ui';

const TABS = ['server', 'backups', 'accounts', 'ai'] as const;

export default function AdminPage(_props: { userId?: string }) {
  const { t } = useLang();
  const [tab, setTab] = useUrlTab<(typeof TABS)[number]>(TABS, 'server');
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [companies, setCompanies] = useState<Company[]>([]);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  // new user form
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [sysadmin, setSysadmin] = useState(false);

  // new company form
  const [companyName, setCompanyName] = useState('');
  const [currency, setCurrency] = useState('CAD');

  async function refresh() {
    try {
      const [u, c] = await Promise.all([listUsers(), myCompanies()]);
      setUsers(u.users ?? []);
      setCompanies(c.companies ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
  }, []);

  async function handleCreateUser(e: FormEvent) {
    e.preventDefault();
    setError('');
    setOk('');
    setBusy(true);
    try {
      await createUser({ email, password, is_sysadmin: sysadmin });
      setOk(t('admin.userCreated').replace('{email}', email));
      setEmail('');
      setPassword('');
      setSysadmin(false);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('admin.createUserFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleCreateCompany(e: FormEvent) {
    e.preventDefault();
    setError('');
    setOk('');
    setBusy(true);
    try {
      const c = await createCompany({ name: companyName, base_currency: currency });
      setOk(t('admin.companyCreated').replace('{name}', c.Name));
      setCompanyName('');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('admin.createCompanyFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function toggleActive(u: AdminUser) {
    if (u.Active && !(await confirm({
      title: `${t('admin.disable')} · ${u.Email}`, body: t('admin.disableConfirm').replace('{email}', u.Email), confirmLabel: t('admin.disable'), danger: true,
    }))) return;
    setError('');
    try {
      await setUserActive(u.ID, !u.Active);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  async function handleSetFiscalYearStart(c: Company, input: HTMLInputElement) {
    setError('');
    try {
      await setCompanyFiscalYearStart(c.ID, input.value);
      await refresh();
    } catch (err) {
      // Show what is actually saved, not the rejected date.
      input.value = c.FiscalYearStart ?? '';
      setError(err instanceof Error ? err.message : t('admin.saveFailed'));
    }
  }

  return (
    <div className="page">
      <main className="content">
        <section className="card list-card">
          <div className="list-head">
            <h2>{t('admin.title')}</h2>
            <div className="scope-tabs" role="tablist">
              {TABS.map((k) => (
                <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? 'pill active' : 'pill'} onClick={() => setTab(k)}>
                  {t(`admin.tab.${k}`)}
                </button>
              ))}
            </div>
          </div>
        </section>
        {tab === 'server' && <ServerStatus />}
        {tab === 'backups' && <Backups />}
        {tab === 'ai' && <AISettings />}
        {tab === 'accounts' && <div className="admin-grid">
        <section className="card">
          <h2>{t('admin.newUser')}</h2>
          <form onSubmit={handleCreateUser}>
            <label>
              {t('mem.email')}
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required placeholder="user@example.com" />
            </label>
            <label>
              {t('admin.password')}
              <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={10} />
            </label>
            <label className="checkbox-row">
              <input type="checkbox" checked={sysadmin} onChange={(e) => setSysadmin(e.target.checked)} />
              {t('admin.isSysadmin')}
            </label>
            <button className="primary" type="submit" disabled={busy}>{t('admin.create')}</button>
          </form>
        </section>

        <section className="card">
          <h2>{t('admin.newCompany')}</h2>
          <form onSubmit={handleCreateCompany}>
            <label>
              {t('admin.companyName')}
              <input value={companyName} onChange={(e) => setCompanyName(e.target.value)} required placeholder={t('party.namePh')} />
            </label>
            <label>
              {t('admin.currency')}
              <input value={currency} onChange={(e) => setCurrency(e.target.value)} className="w-60" required />
            </label>
            <p className="muted small">{t('admin.provisionHint')}</p>
            <button className="primary" type="submit" disabled={busy}>{t('admin.create')}</button>
          </form>
        </section>

        <section className="card list-card">
          <h2>{t('admin.users')}（{users.length}）</h2>
          <table className="report">
            <thead>
              <tr><th>{t('mem.email')}</th><th>{t('admin.isSysadmin')}</th><th>{t('mem.status')}</th><th /></tr>
            </thead>
            <tbody>
              {users.length === 0 && <tr><td colSpan={4} className="muted">{t('doc.empty')}</td></tr>}
              {users.map((u) => (
                <tr key={u.ID}>
                  <td>{u.Email}</td>
                  <td>{u.IsSysadmin ? t('common.yes') : '—'}</td>
                  <td><span className={u.Active ? 'badge-ok' : 'badge-muted'}>{u.Active ? 'active' : 'disabled'}</span></td>
                  <td>
                    <button className={u.Active ? 'ghost danger' : 'ghost'} onClick={() => toggleActive(u)}>
                      {u.Active ? t('admin.disable') : t('admin.active')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>

        <section className="card list-card">
          <h2>{t('admin.companies')}（{companies.length}）</h2>
          <table className="report">
            <thead>
              <tr>
                <th>{t('doc.name')}</th>
                <th>{t('admin.currency')}</th>
                <th>{t('admin.fiscalYear')}</th>
                <th>{t('mem.role')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {companies.map((c) => (
                <tr key={c.ID}>
                  <td>{c.Name}</td>
                  <td>{c.BaseCurrency}</td>
                  <td>
                    <input
                      type="date"
                      defaultValue={c.FiscalYearStart ?? ''}
                      className="w-120"
                      onBlur={(e) => {
                        if (e.target.value && e.target.value !== c.FiscalYearStart) {
                          handleSetFiscalYearStart(c, e.target);
                        }
                      }}
                    />
                  </td>
                  <td><span className="badge-info">{c.Role ?? '—'}</span></td>
                  <td>
                    <Link className="ghost" to={`/c/${c.ID}/members`}>{t('nav.members')}</Link>
                    <Link className="ghost primary" to={`/c/${c.ID}`}>{t('admin.enter')}</Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>

        <div className="admin-msgs">
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </div>
        </div>}
      </main>
    </div>
  );
}