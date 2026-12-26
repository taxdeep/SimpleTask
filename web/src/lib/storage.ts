/**
 * What this browser remembers for its user. The browser may refuse to store
 * anything (private windows, blocked site data): reads then give nothing and
 * writes do nothing, so every page still opens.
 */
export function getItem(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function setItem(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    // It lasts until the page is closed.
  }
}

export function removeItem(key: string): void {
  try {
    localStorage.removeItem(key);
  } catch {
    // Nothing was stored.
  }
}

/** The stored value, or the fallback when there is none or it cannot be read. */
export function getJSON<T>(key: string, fallback: T): T {
  try {
    return (JSON.parse(getItem(key) ?? 'null') as T | null) ?? fallback;
  } catch {
    return fallback;
  }
}

export const setJSON = (key: string, value: unknown): void => setItem(key, JSON.stringify(value));

/** A stored list of texts; anything else gives the fallback. */
export function getList(key: string, fallback: string[] = []): string[] {
  const v = getJSON<unknown>(key, null);
  return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : fallback;
}
