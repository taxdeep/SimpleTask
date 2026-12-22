import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

/**
 * A page's current tab kept in the URL as ?tab= (UI-LAYOUT-043, audit A-21):
 * a refresh, the back button or a shared link opens the same tab. An unknown
 * or missing value falls back to `fallback`. The setter replaces the history
 * entry, so switching tabs does not pile up back-button steps; `extra` sets
 * (or, with '', removes) other parameters in the same update.
 */
export function useUrlTab<T extends string>(
  tabs: readonly T[], fallback: T,
): [T, (tab: T, extra?: Record<string, string>) => void] {
  const [params, setParams] = useSearchParams();
  const raw = params.get('tab') as T | null;
  const tab = raw && tabs.includes(raw) ? raw : fallback;
  const setTab = useCallback((next: T, extra?: Record<string, string>) => {
    setParams((prev) => {
      const p = new URLSearchParams(prev);
      p.set('tab', next);
      for (const [k, v] of Object.entries(extra ?? {})) {
        if (v) p.set(k, v); else p.delete(k);
      }
      return p;
    }, { replace: true });
  }, [setParams]);
  return [tab, setTab];
}
