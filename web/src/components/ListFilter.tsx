import { RefObject, useEffect, useRef } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useLang } from '../lib/i18n';
import { scrollBehavior } from '../lib/motion';

/**
 * The list filter text, kept in the URL as `?q=` so the global search can
 * link straight to a filtered list (e.g. /c/:id/ar?q=INV-001) and the filter
 * survives a reload.
 *
 * Also returns a ref for the list's container: when the filter is set from
 * outside (the global search), the list is scrolled into view, since on the
 * AR / AP screens it sits below the entry form. Typing in the filter box
 * itself doesn't scroll.
 */
export function useListFilter<T extends HTMLElement = HTMLElement>(): [string, (q: string) => void, RefObject<T | null>] {
  const [params, setParams] = useSearchParams();
  const q = params.get('q') ?? '';
  const revealRef = useRef<T | null>(null);
  useEffect(() => {
    if (!q || document.activeElement?.closest('.list-filter')) return;
    revealRef.current?.scrollIntoView({ behavior: scrollBehavior(), block: 'start' });
  }, [q]);
  function setQ(v: string) {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (v) next.set('q', v);
        else next.delete('q');
        return next;
      },
      { replace: true },
    );
  }
  return [q, setQ, revealRef];
}

/** A small search box above a list, with a clear button and a match count. */
export default function ListFilter({
  value,
  onChange,
  shown,
  total,
  placeholder,
}: {
  value: string;
  onChange: (v: string) => void;
  /** Rows currently visible. */
  shown: number;
  /** Rows before filtering. */
  total: number;
  placeholder?: string;
}) {
  const { t } = useLang();
  return (
    <div className="list-filter">
      <span className="list-filter-icon" aria-hidden>⌕</span>
      <input
        type="search"
        value={value}
        placeholder={placeholder ?? t('search.filter')}
        aria-label={placeholder ?? t('search.filter')}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && value) {
            e.preventDefault();
            onChange('');
          }
        }}
      />
      {value && (
        <>
          <span className="list-filter-count">{shown} / {total}</span>
          <button type="button" className="ghost list-filter-clear" onClick={() => onChange('')} title={t('search.clear')}>
            ✕
          </button>
        </>
      )}
    </div>
  );
}
