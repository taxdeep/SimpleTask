/** Every row of a paged list, page after page; a row that moved between pages while reading counts once. */
export async function readAll<T extends { id: string }>(page: (cursor: string) => Promise<{ items: T[]; next_cursor: string | null }>): Promise<T[]> {
  const rows = new Map<string, T>();
  let cursor = '';
  do {
    const p = await page(cursor);
    for (const r of p.items) rows.set(r.id, r);
    cursor = p.next_cursor ?? '';
  } while (cursor);
  return [...rows.values()];
}
