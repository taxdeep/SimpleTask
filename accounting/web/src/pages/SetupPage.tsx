import { FormEvent, useState } from 'react';
import { createSetup } from '../lib/api';

export default function SetupPage({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [password2, setPassword2] = useState('');
  const [company, setCompany] = useState('My Company');
  const [currency, setCurrency] = useState('CAD');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    if (password.length < 10) {
      setError('密码至少 10 位');
      return;
    }
    if (password !== password2) {
      setError('两次输入的密码不一致');
      return;
    }
    setBusy(true);
    try {
      await createSetup({ email, password, company_name: company, base_currency: currency });
      await onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : '设置失败');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-wrap">
      <form className="card login-card" onSubmit={handleSubmit}>
        <h1>欢迎使用账本</h1>
        <p className="muted">
          首次启动，请设置<strong>系统管理员</strong>账号。该账号可以创建公司、创建用户，
          并在任意公司分配角色。
        </p>

        <label>
          系统管理员邮箱
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required placeholder="you@example.com" />
        </label>
        <label>
          密码（至少 10 位）
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required placeholder="••••••••••" />
        </label>
        <label>
          确认密码
          <input type="password" value={password2} onChange={(e) => setPassword2(e.target.value)} autoComplete="new-password" required placeholder="••••••••••" />
        </label>
        <label>
          账套名称
          <input value={company} onChange={(e) => setCompany(e.target.value)} required />
        </label>
        <label>
          本位币
          <input value={currency} onChange={(e) => setCurrency(e.target.value)} className="w-60" required />
        </label>

        {error && <div className="error">{error}</div>}

        <button className="primary" type="submit" disabled={busy}>
          {busy ? '创建中…' : '创建并进入'}
        </button>
      </form>
    </div>
  );
}
