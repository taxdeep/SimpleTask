import { FormEvent, useState } from 'react';
import { createSetup } from '../lib/api';
import { useLang } from '../lib/i18n';
import ActionError from '../components/ActionError';

export default function SetupPage({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [password2, setPassword2] = useState('');
  const [company, setCompany] = useState('My Company');
  const [currency, setCurrency] = useState('CAD');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const { t } = useLang();

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    if (password.length < 10) {
      setError(t('setup.pwShort'));
      return;
    }
    if (password !== password2) {
      setError(t('setup.pwMismatch'));
      return;
    }
    setBusy(true);
    try {
      await createSetup({ email, password, company_name: company, base_currency: currency });
      await onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('setup.failed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-wrap">
      <form className="card login-card" onSubmit={handleSubmit}>
        <h1>{t('setup.title')}</h1>
        <p className="muted">
          {t('setup.introPre')}<strong>{t('setup.introStrong')}</strong>{t('setup.introPost')}
        </p>

        <label>
          {t('setup.email')}
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required placeholder="you@example.com" />
        </label>
        <label>
          {t('setup.password')}
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required placeholder="••••••••••" />
        </label>
        <label>
          {t('setup.confirm')}
          <input type="password" value={password2} onChange={(e) => setPassword2(e.target.value)} autoComplete="new-password" required placeholder="••••••••••" />
        </label>
        <label>
          {t('setup.companyName')}
          <input value={company} onChange={(e) => setCompany(e.target.value)} required />
        </label>
        <label>
          {t('admin.currency')}
          <input value={currency} onChange={(e) => setCurrency(e.target.value)} className="w-60" required />
        </label>

        <ActionError text={error} />

        <button className="primary" type="submit" disabled={busy}>
          {busy ? t('setup.creating') : t('setup.submit')}
        </button>
      </form>
    </div>
  );
}
