import { useMemo, useRef } from 'react';

/**
 * A key the server recognises a request by: sent again with the same key, it
 * answers with what the first one recorded instead of recording it twice.
 * (crypto.randomUUID is missing on plain http, getRandomValues is not.)
 */
export function newIdemKey(scope: string): string {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('');
  return `web:${scope}:${id}`;
}

/**
 * The key of a form. It stays through every failure, whatever is changed in
 * the form, because the reply that got lost may have been a success; only
 * what was recorded gets a new one (renew), for the form's next use.
 */
export function useIdemKey(scope: string): { readonly current: string; renew: () => void } {
  const key = useRef('');
  if (!key.current) key.current = newIdemKey(scope);
  return useMemo(() => ({
    get current() { return key.current; },
    renew: () => { key.current = newIdemKey(scope); },
  }), [scope]);
}
