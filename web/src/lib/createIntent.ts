import { useEffect } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { scrollBehavior } from './motion';

/**
 * The "＋ New" menu opens a page with ?new=<form>. The page marks the form's
 * container with data-create="<form>" and, when the form is behind a tab or
 * a toggle, switches to it with useCreateIntent. The shell (useCreateFocus)
 * then scrolls to the form, focuses its first field, flashes it and drops
 * ?new from the URL so a refresh does not repeat it.
 */

/** Run fn when the page is opened for one of these forms. */
export function useCreateIntent(names: string[], fn: (name: string) => void) {
  const [params] = useSearchParams();
  const want = params.get('new') ?? '';
  useEffect(() => {
    if (want && names.includes(want)) fn(want);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [want]);
}

const FIELD =
  'input:not([type=hidden]):not([type=checkbox]):not([disabled]):not([readonly]), select:not([disabled]), textarea:not([disabled])';

/** Shell side: bring the form named by ?new into view (waits for it to render). */
export function useCreateFocus() {
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const want = params.get('new') ?? '';
  useEffect(() => {
    if (!want) return;
    let tries = 0;
    let timer = 0;
    const drop = () => {
      const next = new URLSearchParams(window.location.search);
      next.delete('new');
      setParams(next, { replace: true });
    };
    const look = () => {
      const el = document.querySelector<HTMLElement>(`[data-create~="${CSS.escape(want)}"]`);
      if (!el) {
        if (tries++ < 50) timer = window.setTimeout(look, 100);
        else drop();
        return;
      }
      el.scrollIntoView({ block: 'start', behavior: scrollBehavior() });
      el.querySelector<HTMLElement>(FIELD)?.focus({ preventScroll: true });
      el.classList.remove('create-flash');
      void el.offsetWidth; // restart the animation
      el.classList.add('create-flash');
      window.setTimeout(() => el.classList.remove('create-flash'), 1600);
      drop();
    };
    timer = window.setTimeout(look, 50);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [want, location.pathname]);
}
