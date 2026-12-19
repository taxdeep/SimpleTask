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
import { useLang } from '../lib/i18n';

const ROLE_LABEL: Record<string, string> = {
  owner: '所有者',
  admin: '管理员',
  accountant: '会计',
  viewer: '只读',
};

export default function MembersPage(_props: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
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
      setError(e instanceof Error ? e.message : '加载失败');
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
      setOk(`已添加 ${email} 为 ${ROLE_LABEL[role] ?? role}`);
      setEmail('');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : '添加成员失败');
    } finally {
      setBusy(false);
    }
  }

  async function changeRole(m: Member, next: string) {
    setError('');
    setOk('');
    try {
      await setMemberRole(companyID, m.UserID, next);
      setOk(`${m.Email} 的{t('mem.role')}已改为 ${ROLE_LABEL[next] ?? next}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : '修改角色失败');
    }
  }

  async function handleRemove(m: Member) {
    setError('');
    setOk('');
    try {
      await removeMember(companyID, m.UserID);
      setOk(`已移除 ${m.Email}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : '移除失败');
    }
  }

  return (
    <div className="page">
<main className="content">
        <section className="card">
          <h2>{t('mem.add')}</h2>
          <p className="muted small">
            用户需先由系统管理员创建。添加后，该用户即可切换到此公司，并拥有下面指定的角色。
          </p>
          <form className="form-row" onSubmit={handleAdd}>
            <label className="grow">
              {t('mem.email')}
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required placeholder="user@example.com" />
            </label>
            <label>
              角色
              <select value={role} onChange={(e) => setRole(e.target.value)}>
                {ROLES.map((r) => (
                  <option key={r} value={r}>{ROLE_LABEL[r]}</option>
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
                    <select value={m.Role} onChange={(e) => changeRole(m, e.target.value)}>
                      {ROLES.map((r) => (
                        <option key={r} value={r}>{ROLE_LABEL[r]}</option>
                      ))}
                    </select>
                  </td>
                  <td><span className={m.Active ? 'badge-ok' : 'badge-muted'}>{m.Active ? 'active' : 'disabled'}</span></td>
                  <td>
                    <button className="ghost danger" onClick={() => handleRemove(m)}>{t('mem.remove')}</button>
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