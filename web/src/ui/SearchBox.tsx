import {
  useEffect,
  useRef,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type RefObject,
} from 'react';
import { useSearchParams } from 'react-router-dom';
import { Search, X } from 'lucide-react';
import { IconButton } from './IconButton';
import { useLang } from '../lib/i18n';
import { useShortcut } from './shortcuts';

/**
 * Copied from components/ListFilter.tsx. Keeps `?q=` and the reveal ref, but
 * scrolling is instant and only as far as needed (AI-RULE-009 / item 14).
 */
export function useListFilter<T extends HTMLElement = HTMLElement>(): [string, (q: string) => void, RefObject<T | null>] {
  const [params, setParams] = useSearchParams();
  const q = params.get('q') ?? '';
  const revealRef = useRef<T | null>(null);
  useEffect(() => {
    if (!q || document.activeElement?.closest('.ui-searchbox')) return;
    revealRef.current?.scrollIntoView({ block: 'nearest' });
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

export interface SearchBoxProps {
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  ariaLabel: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
}

/** Pages opt into the first keyboard-focusable row via tabindex={-1},
 *  role="row" or data-list-row; SearchBox never invents business selectors. */
function focusList(): void {
  const rows = document.querySelectorAll<HTMLElement>(
    'tbody tr[tabindex], [role="row"][tabindex], [data-list-row]',
  );
  const row = Array.from(rows).find((el) => el.offsetParent !== null);
  row?.focus();
}

/** C-SEARCHBOX (components/02). Immediate in-memory filtering, no debounce. */
export function SearchBox({ value, onChange, placeholder, ariaLabel, onKeyDown }: SearchBoxProps) {
  const { t } = useLang();
  const inputRef = useRef<HTMLInputElement>(null);

  // UI-KEY-015: intercept Ctrl+F only while this page actually has a SearchBox.
  useShortcut('Ctrl+F', () => inputRef.current?.focus(), { allowInInput: true });

  function clear() {
    onChange('');
    inputRef.current?.focus();
  }

  function handleKey(e: KeyboardEvent<HTMLInputElement>) {
    if (onKeyDown) onKeyDown(e);
    if (e.defaultPrevented) return;
    if (e.key === 'Escape') {
      if (value) { e.preventDefault(); clear(); }
      else { e.preventDefault(); focusList(); }
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      focusList();
    }
  }

  return (
    <div className="ui-searchbox">
      <Search className="ui-searchbox-icon" aria-hidden="true" />
      <input
        ref={inputRef}
        type="search"
        value={value}
        placeholder={placeholder}
        aria-label={ariaLabel}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={handleKey}
      />
      {value && <IconButton icon={X} label={t('search.clear')} onClick={clear} />}
    </div>
  );
}
