import { KeyboardEvent, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { rank } from '../lib/search';
import Highlight from './Highlight';
import { NO_AUTOFILL } from '../lib/noAutofill';

/** One choice in a Combobox. */
export interface ComboOption {
  value: string;
  /** Main text, shown in the input once picked and searched first. */
  label: string;
  /** Secondary text shown dimmed on the right (e.g. an email). Searched too. */
  hint?: string;
  /** Extra hidden words to match on (e.g. phone, tax number). */
  keywords?: string;
}

export interface ComboboxProps {
  value: string;
  onChange: (value: string) => void;
  options: ComboOption[];
  placeholder?: string;
  className?: string;
  /**
   * Free-text mode: whatever is typed IS the value (onChange on every
   * keystroke) and the options are only suggestions — for fields like a
   * currency code that may legitimately be outside the list.
   */
  freeText?: boolean;
  /** An extra first option that sets the value to "" (e.g. "No tax"). */
  emptyLabel?: string;
  /**
   * Whether ArrowDown opens the menu when it is closed. Turn off inside
   * LineGrid, where ArrowDown on a closed cell moves to the next line
   * (Alt+ArrowDown still opens it).
   */
  arrowOpens?: boolean;
  /** Most options rendered at once; typing narrows the rest. */
  maxItems?: number;
  disabled?: boolean;
  ariaLabel?: string;
  /** Text shown when nothing matches. */
  noMatchText?: string;
}

/**
 * Combobox — a typeahead picker: an input that filters its options as you
 * type, with the matched text highlighted.
 *
 * Keyboard: type to filter · ↑/↓ move · Enter picks · Esc reverts · Tab picks
 * the highlighted option if you had typed. When the menu is closed, Enter and
 * arrow keys are left alone so a surrounding grid can navigate.
 *
 * The menu is portalled to <body> with fixed positioning so it is never
 * clipped by a scrolling card or table cell.
 */
export default function Combobox({
  value,
  onChange,
  options,
  placeholder,
  className,
  freeText = false,
  emptyLabel,
  arrowOpens = true,
  maxItems = 60,
  disabled,
  ariaLabel,
  noMatchText = '—',
}: ComboboxProps) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLUListElement | null>(null);
  const listId = useId();
  const [focused, setFocused] = useState(false);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  // Whether the user typed since focusing. Until they do, the menu shows every
  // option (not filtered by the current label) so the list is browsable.
  const [dirty, setDirty] = useState(false);
  const [active, setActive] = useState(0);
  const [pos, setPos] = useState<{ top?: number; bottom?: number; left: number; width: number } | null>(null);

  const selected = options.find((o) => o.value === value);
  // A value with no matching option (e.g. a default code before the options
  // load, or free text) is shown as-is rather than blanked out.
  const display = freeText ? value : selected ? selected.label : value;

  const items = useMemo<ComboOption[]>(() => {
    const q = dirty ? query : '';
    const ranked = rank(options, q, (o) => [o.label, o.value, o.hint, o.keywords]);
    const head = emptyLabel !== undefined && !q.trim() ? [{ value: '', label: emptyLabel }] : [];
    return [...head, ...ranked];
  }, [options, query, dirty, emptyLabel]);
  const shown = items.slice(0, maxItems);

  function place() {
    const el = inputRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const below = window.innerHeight - r.bottom;
    const width = Math.max(r.width, 220);
    // Flip above the input when there is little room below.
    if (below < 220 && r.top > below) setPos({ bottom: window.innerHeight - r.top + 2, left: r.left, width });
    else setPos({ top: r.bottom + 2, left: r.left, width });
  }

  // Keep the menu glued to the input while the page or a container scrolls.
  useLayoutEffect(() => {
    if (!open) return;
    place();
    window.addEventListener('scroll', place, true);
    window.addEventListener('resize', place);
    return () => {
      window.removeEventListener('scroll', place, true);
      window.removeEventListener('resize', place);
    };
  }, [open]);

  // Keep the highlighted option visible.
  useEffect(() => {
    if (!open) return;
    listRef.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active, open]);

  function openMenu() {
    if (disabled) return;
    // Start on the current value so ↓ continues from it.
    const at = dirty ? 0 : Math.max(0, items.findIndex((o) => o.value === value));
    setActive(at);
    setOpen(true);
  }

  function close() {
    setOpen(false);
    setDirty(false);
  }

  function pick(opt: ComboOption) {
    onChange(opt.value);
    setQuery(freeText ? opt.value : opt.label);
    close();
  }

  /** Resolve typed-but-not-picked text when focus leaves. */
  function settle() {
    if (freeText || !dirty) return close();
    const q = query.trim().toLowerCase();
    if (q === '' && emptyLabel !== undefined) {
      onChange('');
    } else {
      // Accept an exact code / label, e.g. typing "4000" then tabbing away.
      const exact = options.find((o) => o.value.toLowerCase() === q || o.label.toLowerCase() === q);
      if (exact) onChange(exact.value);
      // Anything else reverts to the previous value (display re-derives it).
    }
    close();
  }

  function handleKey(e: KeyboardEvent<HTMLInputElement>) {
    switch (e.key) {
      case 'ArrowDown':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? (a + 1) % shown.length : 0));
        } else if (arrowOpens || e.altKey) {
          e.preventDefault();
          openMenu();
        }
        return;
      case 'ArrowUp':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? (a - 1 + shown.length) % shown.length : 0));
        }
        return;
      case 'Enter':
        if (open) {
          e.preventDefault();
          if (shown[active]) pick(shown[active]);
          else close();
        }
        return;
      case 'Escape':
        if (open) {
          e.preventDefault();
          e.stopPropagation();
          setQuery(display);
          close();
        }
        return;
      case 'Tab':
        // Don't swallow Tab: pick what's highlighted, then let focus move.
        if (open && dirty && shown[active]) pick(shown[active]);
        else if (open) close();
        return;
    }
  }

  const activeId = open && shown[active] ? `${listId}-${active}` : undefined;

  return (
    <>
      <input
        ref={inputRef}
        className={`combo-input ${className ?? ''}`}
        role="combobox"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={activeId}
        autoComplete="off"
        spellCheck={false}
        {...NO_AUTOFILL}
        disabled={disabled}
        placeholder={placeholder}
        title={focused ? undefined : display}
        value={focused && dirty ? query : display}
        onFocus={(e) => {
          setFocused(true);
          setQuery(display);
          setDirty(false);
          const el = e.currentTarget;
          // Select all so typing replaces the current choice.
          setTimeout(() => el.select(), 0);
        }}
        onBlur={() => {
          setFocused(false);
          settle();
        }}
        onClick={() => (open ? undefined : openMenu())}
        onChange={(e) => {
          const v = e.target.value;
          setQuery(v);
          setDirty(true);
          setActive(0);
          setOpen(true);
          if (freeText) onChange(v);
        }}
        onKeyDown={handleKey}
      />
      {open && pos &&
        createPortal(
          <ul
            ref={listRef}
            id={listId}
            role="listbox"
            className="combo-menu"
            style={{ top: pos.top, bottom: pos.bottom, left: pos.left, minWidth: pos.width }}
            // Keep focus in the input so blur doesn't fire before the click.
            onMouseDown={(e) => e.preventDefault()}
          >
            {shown.length === 0 && <li className="combo-empty">{noMatchText}</li>}
            {shown.map((o, i) => (
              <li
                key={`${o.value}\u0000${i}`}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={o.value === value}
                data-active={i === active}
                className={`combo-opt ${i === active ? 'active' : ''} ${o.value === value ? 'selected' : ''}`}
                onMouseEnter={() => setActive(i)}
                onClick={() => pick(o)}
              >
                <span className="combo-label">
                  <Highlight text={o.label} query={dirty ? query : ''} />
                </span>
                {o.hint && (
                  <span className="combo-hint">
                    <Highlight text={o.hint} query={dirty ? query : ''} />
                  </span>
                )}
              </li>
            ))}
            {items.length > shown.length && (
              <li className="combo-more">+{items.length - shown.length} …</li>
            )}
          </ul>,
          document.body,
        )}
    </>
  );
}
