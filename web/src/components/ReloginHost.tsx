import { FormEvent, KeyboardEvent, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { login, me, onSessionEnd, sessionLost } from '../lib/api';
import { useLang } from '../lib/i18n';
import { dropLeaveGuards } from '../lib/leaveGuard';
import { announceSession, onSessionChange } from '../lib/session';
import { toast } from '../ui';
import { popShortcutScope, pushShortcutScope } from '../ui/shortcuts';
import ActionError from './ActionError';

/** Why it asks: the session ran out, or another tab logged out or logged somebody else in. */
type Why = 'ended' | 'out' | 'other';

/**
 * Asks for a login when the session has ended, over the page as it is: what
 * was typed stays, and can be posted afterwards. Mounted once, while somebody
 * is logged in. Somebody else logging in starts from the home page.
 */
export default function ReloginHost({ userId }: { userId: string }) {
  const { t } = useLang();
  const [open, setOpen] = useState(false);
  const [why, setWhy] = useState<Why>('ended');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const done = useRef<() => void>(() => {});
  const box = useRef<HTMLFormElement>(null);

  useEffect(() => onSessionEnd(() => new Promise<void>((resolve) => {
    done.current = resolve;
    setOpen(true);
  })), []);

  function close(message: string) {
    setPassword('');
    setError('');
    setOpen(false);
    setWhy('ended');
    done.current();
    toast.success(message);
  }

  // All tabs share one session. Back as this user in another tab: nothing to ask here.
  const other = useRef<(id: string) => void>(() => {});
  other.current = (id) => {
    if (id === userId) {
      if (open) close(t('session.resumed'));
      return;
    }
    setWhy(id ? 'other' : 'out');
    sessionLost();
  };
  useEffect(() => onSessionChange((id) => other.current(id)), []);

  useEffect(() => {
    if (!open) return;
    const before = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const root = document.getElementById('root');
    const mine = !!root && !root.hasAttribute('inert');
    if (mine) root.setAttribute('inert', '');
    pushShortcutScope();
    box.current?.querySelector('input')?.focus();
    return () => {
      popShortcutScope();
      if (mine) root.removeAttribute('inert');
      if (before?.isConnected) before.focus();
    };
  }, [open]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await login(email, password);
      const u = await me();
      announceSession(u.user_id);
      if (u.user_id !== userId) {
        leave();
        return;
      }
      close(t('session.back'));
    } catch (err) {
      setError(err instanceof Error ? err.message : t('login.failed'));
    }
    setBusy(false);
  }
  function leave() {
    dropLeaveGuards();
    window.location.assign('/');
  }
  /** Keep the focus in here. */
  function onKeyDown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key !== 'Tab') return;
    const items = [...box.current?.querySelectorAll<HTMLElement>('input, button:not([disabled])') ?? []];
    const [end, start] = e.shiftKey ? [items[0], items[items.length - 1]] : [items[items.length - 1], items[0]];
    if (document.activeElement !== end) return;
    e.preventDefault();
    start.focus();
  }

  if (!open) return null;
  return createPortal(
    <div className="ui-dialog-overlay is-open relogin">
      <form ref={box} className="ui-dialog ui-dialog--sm" role="dialog" aria-modal="true" aria-labelledby="relogin-title" onSubmit={submit} onKeyDown={onKeyDown}>
        <div className="ui-confirm-body">
          <h2 id="relogin-title" className="ui-confirm-title">{t(why === 'other' ? 'session.otherTitle' : why === 'out' ? 'session.outTitle' : 'session.title')}</h2>
          <p className="ui-confirm-text">{t(why === 'other' ? 'session.otherBody' : 'session.body')}</p>
          <label>{t('login.email')}
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
          </label>
          <label>{t('login.password')}
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
          </label>
          <ActionError text={error} />
        </div>
        <div className="ui-dialog-footer ui-confirm-footer">
          <div className="ui-dialog-footer-right">
            <button type="button" className="ghost" title={t('session.leaveHint')} onClick={leave}>{t(why === 'other' ? 'session.home' : 'session.leave')}</button>
            <button type="submit" className="primary" disabled={busy}>{t(busy ? 'login.signingIn' : 'login.submit')}</button>
          </div>
        </div>
      </form>
    </div>,
    document.body,
  );
}
