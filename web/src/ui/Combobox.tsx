import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type KeyboardEventHandler } from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown, Loader2, X } from 'lucide-react';
import { rank } from '../lib/search';
import { useLang } from '../lib/i18n';
import Highlight from '../components/Highlight';
import { usePopover } from './popover';
import { NO_AUTOFILL } from '../lib/noAutofill';

/** One choice in a Combobox (component spec 02 C-COMBOBOX). */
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
  /**
   * Free-text mode: whatever is typed IS the value (onChange on every
   * keystroke) and the options are only suggestions — for a currency code that
   * may legitimately be outside the list.
   */
  freeText?: boolean;
  /**
   * With freeText: Enter and Tab keep what was typed unless an option was
   * reached with the arrow keys — for a name that need not be in the list,
   * where the closest match may be someone else.
   */
  keepTyped?: boolean;
  /**
   * An extra first option that sets the value to "" (e.g. "No tax"). An emptied
   * box then means it too, once focus leaves; until then Esc brings the value back.
   */
  emptyLabel?: string;
  /** ArrowDown opens the menu when closed. Forced off inside a grid. */
  arrowOpens?: boolean;
  /** Most options rendered at once; typing narrows the rest. Default 60. */
  maxItems?: number;
  disabled?: boolean;
  ariaLabel?: string;
  /** Row shown when nothing matches. Defaults to the shared no-match key. */
  noMatchText?: string;
  /** Row shown when options is empty and not loading (UI-SEL-005). */
  emptyText?: string;
  /** Read-only can focus but cannot open or edit (component spec 02 item 6). */
  readOnly?: boolean;
  invalid?: boolean;
  /** No clear button; Backspace never empties the value. */
  required?: boolean;
  /** Menu shows a loading row instead of options. */
  loading?: boolean;
  /** Menu shows an error row with a retry link instead of options. */
  error?: string;
  onRetry?: () => void;
  /**
   * Grid cell editor (LineGrid): no border, no clear button, and ArrowDown on
   * a closed cell is left to the grid (Alt+ArrowDown still opens it).
   */
  inGrid?: boolean;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  id?: string;
  /** Menu minimum width; selectors narrow it per their spec (e.g. 320px). */
  menuMinWidth?: number;
}

const COMBO_MIN_WIDTH = 280;
const PAGE_STEP = 8;

/**
 * C-COMBOBOX. Typeahead picker: an input that filters its options as you type,
 * with matched text highlighted. The menu is portalled to <body> with fixed
 * positioning so it is never clipped by a scrolling card or table cell.
 *
 * Keyboard (component spec 02 item 15 ①): type to filter · ↑/↓ move · Enter
 * picks · Esc reverts · Tab picks the highlighted option if you typed; PageUp /
 * PageDown move 8 items, Home / End jump to the first / last item. With the
 * menu closed, Enter and arrows are left alone so a surrounding grid can
 * navigate; callers can intercept any key via onKeyDown (preventDefault wins).
 */
export function Combobox({
  value,
  onChange,
  options,
  placeholder,
  freeText = false,
  keepTyped = false,
  emptyLabel,
  arrowOpens = true,
  maxItems = 60,
  disabled = false,
  ariaLabel,
  noMatchText,
  emptyText,
  readOnly = false,
  invalid = false,
  required = false,
  loading = false,
  error,
  onRetry,
  inGrid = false,
  onKeyDown,
  id,
  menuMinWidth = COMBO_MIN_WIDTH,
}: ComboboxProps) {
  const { t } = useLang();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLUListElement | null>(null);
  const listId = useId();
  const [focused, setFocused] = useState(false);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  // Until the user types, the menu shows every option (not filtered by the
  // current label) so the list is browsable — the legacy `dirty` behaviour.
  const [dirty, setDirty] = useState(false);
  const [active, setActive] = useState(0);
  const pos = usePopover(open, inputRef, menuMinWidth);

  const selected = options.find((o) => o.value === value);
  // A value with no matching option (options not loaded yet, or free text) is
  // shown as-is rather than blanked out (UI-SEL-003).
  const display = freeText ? value : selected ? selected.label : value;

  const items = useMemo(() => rankOptions(options, query, dirty, emptyLabel), [options, query, dirty, emptyLabel]);
  const shown = items.slice(0, maxItems);

  function openMenu() {
    if (disabled || readOnly || loading || error) return;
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
    if (q === '' && emptyLabel !== undefined && !required) {
      onChange('');
    } else {
      // Accept an exact code / label, e.g. typing "4000" then tabbing away.
      const exact = options.find((o) => o.value.toLowerCase() === q || o.label.toLowerCase() === q);
      if (exact) onChange(exact.value);
      // Anything else reverts to the previous value (display re-derives it).
    }
    close();
  }

  function clear() {
    onChange('');
    setQuery('');
    setDirty(false);
    setOpen(false);
    // Keep focus on the input (component spec 02 item 7).
    setTimeout(() => inputRef.current?.focus(), 0);
  }

  function handleKey(e: KeyboardEvent<HTMLInputElement>) {
    // Enter and the arrows belong to the input method while it is composing.
    if (e.nativeEvent.isComposing) return;
    // Caller handler wins: preventDefault short-circuits the internal logic.
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (disabled || readOnly) return;

    switch (e.key) {
      case 'ArrowDown':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? (a + 1) % shown.length : 0));
        } else if ((arrowOpens && !inGrid) || e.altKey) {
          e.preventDefault();
          openMenu();
        }
        return;
      case 'ArrowUp':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? (Math.max(a, 0) - 1 + shown.length) % shown.length : 0));
        }
        return;
      case 'PageDown':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? Math.min(a + PAGE_STEP, shown.length - 1) : 0));
        }
        return;
      case 'PageUp':
        if (open) {
          e.preventDefault();
          setActive((a) => (shown.length ? Math.max(a - PAGE_STEP, 0) : 0));
        }
        return;
      case 'Home':
        if (open) {
          e.preventDefault();
          setActive(0);
        }
        return;
      case 'End':
        if (open) {
          e.preventDefault();
          setActive(shown.length ? shown.length - 1 : 0);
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

  // Keep the highlighted option visible without smooth scrolling.
  useEffect(() => {
    if (!open) return;
    listRef.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active, open]);

  const showClear = focused && !!value && !required && !readOnly && !disabled && !inGrid;
  const activeId = open && shown[active] ? `${listId}-${active}` : undefined;
  const cls = [
    'ui-combobox',
    readOnly ? 'is-readonly' : '',
    disabled ? 'is-disabled' : '',
    invalid ? 'is-invalid' : '',
    inGrid ? 'is-grid cell' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <>
      <div className="ui-combobox-anchor">
        <input
          ref={inputRef}
          id={id}
          className={cls}
          role="combobox"
          aria-label={ariaLabel}
          aria-expanded={open}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={activeId}
          aria-invalid={invalid || undefined}
          autoComplete="off"
          spellCheck={false}
          {...NO_AUTOFILL}
          disabled={disabled}
          readOnly={readOnly}
          placeholder={placeholder}
          title={focused ? undefined : display}
          value={focused && dirty ? query : display}
          onFocus={(e) => {
            setFocused(true);
            setQuery(display);
            setDirty(false);
            const el = e.currentTarget;
            setTimeout(() => el.select(), 0);
          }}
          onBlur={() => {
            setFocused(false);
            settle();
          }}
          onClick={() => {
            if (readOnly) return;
            if (open) return;
            openMenu();
          }}
          onChange={(e) => {
            const v = e.target.value;
            setQuery(v);
            setDirty(true);
            setActive(keepTyped ? -1 : 0);
            setOpen(true);
            if (freeText) onChange(v);
            else if (v === '' && !required && !inGrid && emptyLabel === undefined && value !== '') onChange('');
          }}
          onKeyDown={handleKey}
        />
        {showClear ? (
          <button
            type="button"
            className="ui-combobox-affix ui-combobox-clear"
            aria-label={t('action.clear')}
            onMouseDown={(e) => e.preventDefault()}
            onClick={clear}
          >
            <X aria-hidden="true" />
          </button>
        ) : (
          <ChevronDown className="ui-combobox-affix ui-combobox-chevron" aria-hidden="true" />
        )}
      </div>
      {open && pos && createPortal(
        <ul
          ref={listRef}
          id={listId}
          role="listbox"
          className="ui-combobox-menu"
          style={{
            position: 'fixed', top: pos.top, bottom: pos.bottom, left: pos.left, minWidth: pos.width,
            // Long names widen the list, up to the edge of the window.
            maxWidth: Math.max(pos.width, Math.min(480, window.innerWidth - pos.left - 8)),
          }}
          // Keep focus in the input so blur doesn't fire before a click.
          onMouseDown={(e) => e.preventDefault()}
        >
          {loading ? (
            <li className="ui-combobox-status" role="status">
              <Loader2 className="ui-combobox-spin" aria-hidden="true" />
              <span>{t('common.loading')}</span>
            </li>
          ) : error ? (
            <li className="ui-combobox-status is-error" role="alert">
              <span>{error}</span>
              {onRetry && (
                <button type="button" className="ui-combobox-retry" onClick={onRetry}>
                  {t('ui.action.retry')}
                </button>
              )}
            </li>
          ) : (
            <>
              {shown.length === 0 && (
                <li className="ui-combobox-empty">
                  {options.length === 0 && !loading ? emptyText ?? t('search.noMatch') : noMatchText ?? t('search.noMatch')}
                </li>
              )}
              {shown.map((o, i) => (
                <li
                  key={`${o.value}\u0000${i}`}
                  id={`${listId}-${i}`}
                  role="option"
                  aria-selected={o.value === value}
                  data-active={i === active}
                  className={[
                    'ui-combobox-option',
                    i === active ? 'is-active' : '',
                    o.value === value ? 'is-selected' : '',
                  ].filter(Boolean).join(' ')}
                  onMouseEnter={() => setActive(i)}
                  onClick={() => pick(o)}
                >
                  <span className="ui-combobox-label">
                    <Highlight text={o.label} query={dirty ? query : ''} />
                  </span>
                  {o.hint && (
                    <span className="ui-combobox-hint">
                      <Highlight text={o.hint} query={dirty ? query : ''} />
                    </span>
                  )}
                </li>
              ))}
              {items.length > shown.length && (
                <li className="ui-combobox-more">+{items.length - shown.length} …</li>
              )}
            </>
          )}
        </ul>,
        document.body,
      )}
    </>
  );
}

/** Matching is the same as in the list filters and the global search. */
function rankOptions(options: ComboOption[], query: string, dirty: boolean, emptyLabel?: string): ComboOption[] {
  const q = dirty ? query : '';
  const ranked = rank(options, q, (o) => [o.label, o.value, o.hint, o.keywords]);
  const head = emptyLabel !== undefined && !q.trim() ? [{ value: '', label: emptyLabel }] : [];
  return [...head, ...ranked];
}
