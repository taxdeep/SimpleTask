import { useEffect, useRef } from 'react';
import { useBlocker, type Location } from 'react-router-dom';
import { confirm } from '../ui';
import { useLang } from './i18n';

type Leaves = (from: Location, to: Location) => boolean;

/** What on the page has unsaved input, and which navigations drop it. */
interface Guard {
  armed: boolean;
  leaves: Leaves;
}
const guards = new Set<Guard>();

/** Leave without asking, whatever is unsaved: somebody else has logged in. */
export function dropLeaveGuards(): void {
  guards.clear();
}

/** Whether a form is no longer what it started as. */
export const differs = (a: unknown, b: unknown): boolean => JSON.stringify(a) !== JSON.stringify(b);

const newPath: Leaves = (a, b) => a.pathname !== b.pathname;
const param = (l: Location, k: string) => new URLSearchParams(l.search).get(k) ?? '';
/** For a page of tabs (?tab=): another tab drops the input too. */
export const newTab: Leaves = (a, b) => newPath(a, b) || param(a, 'tab') !== param(b, 'tab');

/**
 * Ask before leaving a page with unsaved input: in-app links, the browser's
 * Back button, and closing or reloading the tab. Returns a function to call
 * just before navigating on purpose (after a save), which lifts the guard.
 * `leaves` says which navigations drop the input; by default a new path.
 * Several may be in use on one page.
 */
export function useLeaveGuard(dirty: boolean, leaves: Leaves = newPath): () => void {
  const released = useRef(false);
  const guard = useRef<Guard>({ armed: false, leaves });
  guard.current.armed = dirty && !released.current;
  guard.current.leaves = leaves;
  useEffect(() => {
    const g = guard.current;
    guards.add(g);
    return () => { guards.delete(g); };
  }, []);
  return () => {
    released.current = true;
    guard.current.armed = false;
  };
}

/** Does the asking for useLeaveGuard. Mounted once: the router holds navigation for one blocker only. */
export function LeaveGuardHost(): null {
  const { t } = useLang();
  const blocker = useBlocker(({ currentLocation, nextLocation }) =>
    [...guards].some((g) => g.armed && g.leaves(currentLocation, nextLocation)));

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    confirm({ title: t('leave.title'), body: t('leave.body'), confirmLabel: t('leave.confirm'), danger: true })
      .then((ok) => (ok ? blocker.proceed() : blocker.reset()));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [blocker.state]);

  useEffect(() => {
    const onUnload = (e: BeforeUnloadEvent) => {
      if ([...guards].some((g) => g.armed)) e.preventDefault();
    };
    window.addEventListener('beforeunload', onUnload);
    return () => window.removeEventListener('beforeunload', onUnload);
  }, []);
  return null;
}
