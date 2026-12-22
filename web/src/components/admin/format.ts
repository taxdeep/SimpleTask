import type { Usage } from '../../lib/types';

/** 1536 → "1.5 KB", in steps of 1024. */
export function bytes(n: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i += 1; }
  return `${i === 0 || n >= 100 ? Math.round(n) : n.toFixed(1)} ${units[i]}`;
}

export const percent = (u: Usage) => (u.total > 0 ? (100 * u.used) / u.total : 0);
