import { useEffect, useRef } from 'react';

/**
 * Reads the page's data again when the user comes back to it after a while:
 * somebody else may have posted meanwhile. `load` must leave what is on
 * screen, and what was typed, in place until the answer is there, and say
 * nothing when there is none.
 */
export function useRefreshOnFocus(load: () => unknown, minAge = 60_000): void {
  const fn = useRef(load);
  fn.current = load;
  useEffect(() => {
    let at = Date.now();
    const back = () => {
      if (document.visibilityState !== 'visible' || Date.now() - at < minAge) return;
      at = Date.now();
      void fn.current();
    };
    document.addEventListener('visibilitychange', back);
    window.addEventListener('focus', back); // another window beside this one
    return () => {
      document.removeEventListener('visibilitychange', back);
      window.removeEventListener('focus', back);
    };
  }, [minAge]);
}
