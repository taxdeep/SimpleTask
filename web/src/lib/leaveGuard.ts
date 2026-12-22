import { useEffect, useRef } from 'react';
import { useBlocker, type Location } from 'react-router-dom';
import { confirm } from '../ui';
import { useLang } from './i18n';

/**
 * Ask before leaving a page with unsaved input: in-app links, the browser's
 * Back button, and closing or reloading the tab. Returns a function to call
 * just before navigating on purpose (after a save), which lifts the guard.
 * `leaves` says which navigations drop the input; by default a new path.
 */
export function useLeaveGuard(
  dirty: boolean,
  leaves: (from: Location, to: Location) => boolean = (a, b) => a.pathname !== b.pathname,
): () => void {
  const { t } = useLang();
  const armed = useRef(false);
  const released = useRef(false);
  armed.current = dirty && !released.current;

  const blocker = useBlocker(({ currentLocation, nextLocation }) =>
    armed.current && leaves(currentLocation, nextLocation));

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    confirm({ title: t('leave.title'), body: t('leave.body'), confirmLabel: t('leave.confirm'), danger: true })
      .then((ok) => (ok ? blocker.proceed() : blocker.reset()));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [blocker.state]);

  useEffect(() => {
    const onUnload = (e: BeforeUnloadEvent) => {
      if (armed.current) e.preventDefault();
    };
    window.addEventListener('beforeunload', onUnload);
    return () => window.removeEventListener('beforeunload', onUnload);
  }, []);

  return () => {
    released.current = true;
    armed.current = false;
  };
}
