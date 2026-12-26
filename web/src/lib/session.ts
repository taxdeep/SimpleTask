import { createContext, useContext } from 'react';
import { setItem } from './storage';

/** The e-mail of who is logged in; '' while nobody is. */
export const UserEmail = createContext('');
export const useUserEmail = (): string => useContext(UserEmail);

/** The user this browser is logged in as. The tabs share the session cookie, so they tell each other. */
const KEY = 'citus.session';

/** Tells the other tabs who is logged in now, '' for nobody. */
export function announceSession(userId: string): void {
  setItem(KEY, userId);
}

/** Calls fn when another tab logs in or out. */
export function onSessionChange(fn: (userId: string) => void): () => void {
  const on = (e: StorageEvent) => { if (e.key === KEY) fn(e.newValue ?? ''); };
  window.addEventListener('storage', on);
  return () => window.removeEventListener('storage', on);
}
