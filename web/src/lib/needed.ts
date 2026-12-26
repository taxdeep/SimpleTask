import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react';
import { useLatest } from './latest';

/** Something a form cannot be filled in without: it is there, or why it is not. */
export interface Needed {
  ready: boolean;
  /** Why it could not be loaded; '' while loading and when it is there. */
  error: string;
  reload: () => void;
}

export const allReady = (of: Needed[]): boolean => of.every((n) => n.ready);

/**
 * Loads what a form needs (accounts, tax codes, customers) and says when that
 * failed: an empty picker looks as if the accounts had been deleted. Show the
 * failure with <LoadProblem>.
 */
export function useNeeded<T>(load: () => Promise<T>, empty: T, deps: unknown[]): Needed & { data: T; setData: Dispatch<SetStateAction<T>> } {
  const [data, setData] = useState(empty);
  const [state, setState] = useState({ ready: false, error: '' });
  const latest = useLatest();
  const fn = useRef(load);
  fn.current = load;
  const none = useRef(empty);
  const reload = useCallback(() => {
    const live = latest();
    fn.current().then((x) => {
      if (!live()) return;
      setData(x);
      setState({ ready: true, error: '' });
    }).catch((e) => {
      // What was loaded before stays in use.
      if (live()) setState((s) => (s.ready ? s : { ready: false, error: e instanceof Error ? e.message : String(e) }));
    });
  }, [latest]);
  useEffect(() => {
    setData(none.current);
    setState({ ready: false, error: '' });
    reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return { ...state, reload, data, setData };
}
