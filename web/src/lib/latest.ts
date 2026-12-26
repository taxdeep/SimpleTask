import { useCallback, useRef } from 'react';

/**
 * For loads that can overtake each other (another account picked before the
 * first one's answer came): start one with `const live = latest()` and use
 * its answer only while live() — until the next one has started.
 */
export function useLatest(): () => () => boolean {
  const n = useRef(0);
  return useCallback(() => {
    const mine = ++n.current;
    return () => mine === n.current;
  }, []);
}
