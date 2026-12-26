import { FormEvent, useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  Member,
  ROLES,
  addMember,
  listMembers,
  removeMember,
  setMemberRole,
} from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import { confirm } from '../ui';

const ROLE_KEY: Record<string, TKey> = {
  owner: 'role.owner',
  admin: 'role.admin',
  accountant: 'role.accountant',
  viewer: 'role.viewer',
};

export default function MembersPage({ userId = '' }: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const roleLabel = (r: string) => (ROLE_KEY[r] ? t(ROLE_KEY[r]) : r);
  const [members, setMembers] = useState<Member[]>([]);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  const [email, setEmail] = useState('');
  const [role, setRole] = useState('accountant');

  async function refresh() {
    try {
      const r = await listMembers(companyID);
      setMembers(r.members ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  async function handleAdd(e: FormEvent) {
    e.preventDefault();
    setError('');
    setOk('');
    setBusy(true);
    try {
      await addMember(companyID, email, role);
      setOk(t('members.added').replace('{email}', email).replace('{role}', roleLabel(role)));
      setEmail('');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('members.addFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function changeRole(m: Member, next: string) {
    if (busy || next === m.Role) return;
    const body = t('members.roleConfirm').replace('{email}', m.Email).replace('{from}', roleLabel(m.Role)).replace('{to}', roleLabel(next));
    if (!(await confirm({
      title: t('members.roleTitle'), confirmLabel: t('members.roleTitle'),
      body: m.UserID === userId ? `${body} ${t('members.roleSelf')}` : body,
    }))) return;
    setError('');
    setOk('');
    setBusy(true);
    try {
      await setMemberRole(companyID, m.UserID, next);
      setOk(t('members.roleChanged').replace('{email}', m.Email).replace('{role}', roleLabel(next)));
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('members.roleFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleRemove(m: Member) {
    if (busy || !(await confirm({
      title: `${t('mem.remove')} · ${m.Email}`, body: t('members.removeConfirm').replace('{email}', m.Email), confirmLabel: t('mem.remove'), danger: true,
    }))) return;
    setError('');
    setOk('');
    setBusy(true);
    try {
      await removeMember(companyID, m.UserID);
      setOk(t('members.removed').replace('{email}', m.Email));
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('members.removeFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
<main className="content">
        <section className="card">
          <h2>{t('mem.add')}</h2>
          <p className="muted small">
            {t('members.hintLong')}
          </p>
          <form className="form-row" onSubmit={handleAdd}>
            <label className="grow">
              {t('mem.email')}
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required placeholder="user@example.com" />
            </label>
            <label>
              {t('mem.role')}
              <select value={role} onChange={(e) => setRole(e.target.value)}>
                {ROLES.map((r) => (
                  <option key={r} value={r}>{roleLabel(r)}</option>
                ))}
              </select>
            </label>
            <button className="primary" type="submit" disabled={busy}>{t('mem.add')}</button>
          </form>
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </section>

        <section className="card list-card">
          <h2>{t('mem.title')}（{members.length}）</h2>
          <table className="report">
            <thead>
              <tr><th>{t('mem.email')}</th><th>{t('mem.role')}</th><th>{t('mem.status')}</th><th /></tr>
            </thead>
            <tbody>
              {members.length === 0 && <tr><td colSpan={4} className="muted">{t('doc.empty')}</td></tr>}
              {members.map((m) => (
                <tr key={m.UserID}>
                  <td>{m.Email}</td>
                  <td>
                    <select value={m.Role} disabled={busy} onChange={(e) => changeRole(m, e.target.value)}>
                      {ROLES.map((r) => (
                        <option key={r} value={r}>{roleLabel(r)}</option>
                      ))}
                    </select>
                  </td>
                  <td><span className={m.Active ? 'badge-ok' : 'badge-muted'}>{m.Active ? 'active' : 'disabled'}</span></td>
                  <td>
                    <button className="ghost danger" type="button" disabled={busy} onClick={() => handleRemove(m)}>{t('mem.remove')}</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </main>
    </div>
  );
}