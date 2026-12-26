import {
  useEffect,
  useId,
  useRef,
  useState,
  type ChangeEvent,
  type FocusEvent,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type MouseEvent,
} from 'react';
import { createPortal } from 'react-dom';
import { Calendar } from 'lucide-react';
import { useLang, type TKey } from '../lib/i18n';
import { addMonths, formatDate, todayStr } from '../lib/fiscalYear';
import { usePopover } from './popover';

export interface DatePickerProps {
  /** YYYY-MM-DD or ''. */
  value: string;
  onChange: (value: string) => void;
  /** Inclusive YYYY-MM-DD bounds (component spec 02 item 10). */
  min?: string;
  max?: string;
  /** Year used for MM-DD / MMDD shorthand. Defaults to the current year. */
  defaultYear?: number;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  /** Its form is not submitted while this is empty. */
  required?: boolean;
  ariaLabel?: string;
  /** Grid cell editor: no border/radius/background (05 §B.6). */
  inGrid?: boolean;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  id?: string;
}

const PANEL_WIDTH = 232;
const PANEL_HEIGHT = 268;
const WEEKDAY_KEYS = [
  'ui.weekday.1', 'ui.weekday.2', 'ui.weekday.3', 'ui.weekday.4',
  'ui.weekday.5', 'ui.weekday.6', 'ui.weekday.7',
] as const;

type ParseOutcome =
  | { ok: true; value: string }
  | { ok: false; reason: 'invalid' | 'outOfRange' };

const ISO_RE = /^(\d{4})-(\d{2})-(\d{2})$/;

function pad(n: number): string {
  return String(n).padStart(2, '0');
}

function isValid(y: number, m: number, d: number): boolean {
  if (m < 1 || m > 12 || d < 1 || d > 31) return false;
  const dt = new Date(y, m - 1, d);
  return dt.getFullYear() === y && dt.getMonth() === m - 1 && dt.getDate() === d;
}

function shiftDays(dateStr: string, n: number): string {
  const m = ISO_RE.exec(dateStr);
  if (!m) return dateStr;
  return formatDate(new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]) + n));
}

/**
 * Parse a typed value per component spec 02 C-DATEPICKER item 10. Separators
 * '-' '/' '.' are equivalent; shorthand MM-DD / MMDD uses defaultYear and a
 * bare D / DD uses the current value's year/month (today when empty). An
 * impossible date such as 02-30 is never rolled forward to a nearby day.
 */
function parseTyped(
  raw: string,
  currentValue: string,
  defaultYear: number,
  min?: string,
  max?: string,
): ParseOutcome {
  const s = raw.trim().replace(/[/.]/g, '-');
  if (s === '') return { ok: true, value: '' };

  const digits = s.replace(/-/g, '');
  let y: number;
  let m: number;
  let d: number;

  if (/^\d{8}$/.test(s) || /^\d{8}$/.test(digits)) {
    const src = /^\d{8}$/.test(s) ? s : digits;
    y = Number(src.slice(0, 4));
    m = Number(src.slice(4, 6));
    d = Number(src.slice(6, 8));
  } else if (/^\d{4}$/.test(digits)) {
    y = defaultYear;
    m = Number(digits.slice(0, 2));
    d = Number(digits.slice(2, 4));
  } else if (/^\d{1,2}$/.test(digits)) {
    d = Number(digits);
    const base = ISO_RE.exec(currentValue);
    const now = new Date();
    y = base ? Number(base[1]) : now.getFullYear();
    m = base ? Number(base[2]) : now.getMonth() + 1;
  } else {
    return { ok: false, reason: 'invalid' };
  }

  if (!isValid(y, m, d)) return { ok: false, reason: 'invalid' };
  const value = `${y}-${pad(m)}-${pad(d)}`;
  if ((min && value < min) || (max && value > max)) {
    return { ok: false, reason: 'outOfRange' };
  }
  return { ok: true, value };
}

/** Monday-first 6×7 grid, matching the Monday-first week rule in P-AP-AGING. */
function buildGrid(viewYear: number, viewMonth: number): string[] {
  const first = new Date(viewYear, viewMonth - 1, 1);
  const mondayOffset = (first.getDay() + 6) % 7;
  const start = new Date(viewYear, viewMonth - 1, 1 - mondayOffset);
  const cells: string[] = [];
  for (let i = 0; i < 42; i += 1) {
    cells.push(formatDate(new Date(start.getFullYear(), start.getMonth(), start.getDate() + i)));
  }
  return cells;
}

/**
 * C-DATEPICKER. A text input with typed-date shortcuts and a portalled
 * Monday-first calendar. The DOM focus stays on the input while the panel is
 * open (aria-activedescendant); the calendar is never a focus trap.
 *
 * Typed text is held in `draft` and only committed on blur / Enter / Tab.
 * An invalid or out-of-range entry keeps the raw text visible and marks the
 * control invalid without calling onChange (component spec 02 item 10).
 */
export function DatePicker({
  value,
  onChange,
  min,
  max,
  defaultYear,
  readOnly = false,
  disabled = false,
  invalid = false,
  required = false,
  ariaLabel,
  inGrid = false,
  onKeyDown,
  id,
}: DatePickerProps) {
  const { t, lang } = useLang();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const gridId = useId();
  const errorId = useId();
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState<'invalid' | 'outOfRange' | null>(null);
  const [open, setOpen] = useState(false);
  const [activeDate, setActiveDate] = useState<string>(() =>
    ISO_RE.test(value) ? value : todayStr());
  const pos = usePopover(open, rootRef, PANEL_WIDTH, PANEL_HEIGHT);

  // An external value reset (e.g. loading a record) discards an uncommitted
  // draft so the displayed text follows the controlled value.
  useEffect(() => {
    setDraft(null);
    setError(null);
    if (ISO_RE.test(value)) setActiveDate(value);
  }, [value]);

  const display = draft ?? value;
  const resolvedYear = defaultYear ?? new Date().getFullYear();
  const isInvalid = invalid || error !== null;
  const errorText = error ? t(error === 'outOfRange' ? 'ui.date.outOfRange' : 'ui.date.invalid') : '';

  // What is typed is not what `value` says: the form must not go out with the
  // old date (lib/validity.ts asks the same of the screens without a form).
  useEffect(() => inputRef.current?.setCustomValidity(errorText), [errorText]);

  function commit() {
    if (draft === null) return;
    const result = parseTyped(draft, value, resolvedYear, min, max);
    if (result.ok) {
      setDraft(null);
      setError(null);
      if (result.value !== value) onChange(result.value);
    } else {
      setError(result.reason);
    }
  }

  function applyDate(next: string) {
    setDraft(null);
    setError(null);
    setActiveDate(next);
    onChange(next);
  }

  function moveActive(n: number) {
    const base = ISO_RE.test(activeDate) ? activeDate : todayStr();
    setActiveDate(shiftDays(base, n));
  }

  function weekEdge(end: boolean) {
    const base = ISO_RE.test(activeDate) ? activeDate : todayStr();
    const m = ISO_RE.exec(base)!;
    const dt = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
    const offset = (dt.getDay() + 6) % 7;
    dt.setDate(dt.getDate() - offset + (end ? 6 : 0));
    setActiveDate(formatDate(dt));
  }

  function pickDate(next: string) {
    applyDate(next);
    setOpen(false);
    // Focus stays on the input even after a calendar click (spec item 7).
    setTimeout(() => inputRef.current?.focus(), 0);
  }

  function handleChange(e: ChangeEvent<HTMLInputElement>) {
    setDraft(e.target.value);
    if (error) setError(null);
  }

  function handleFocus(e: FocusEvent<HTMLInputElement>) {
    if (!disabled && !readOnly) e.currentTarget.select();
  }

  function handleMouseDown(e: MouseEvent<HTMLInputElement>) {
    if (disabled || readOnly) return;
    if (e.currentTarget === document.activeElement) return;
    e.preventDefault();
    e.currentTarget.focus();
    e.currentTarget.select();
  }

  function handleKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.nativeEvent.isComposing) return;
    // Caller handler wins: preventDefault short-circuits internal logic.
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (disabled || readOnly) return;

    if (open) {
      switch (e.key) {
        case 'ArrowLeft':
          e.preventDefault();
          moveActive(-1);
          return;
        case 'ArrowRight':
          e.preventDefault();
          moveActive(1);
          return;
        case 'ArrowUp':
          e.preventDefault();
          moveActive(-7);
          return;
        case 'ArrowDown':
          e.preventDefault();
          moveActive(7);
          return;
        case 'PageUp':
          e.preventDefault();
          setActiveDate(addMonths(ISO_RE.test(activeDate) ? activeDate : todayStr(), -1));
          return;
        case 'PageDown':
          e.preventDefault();
          setActiveDate(addMonths(ISO_RE.test(activeDate) ? activeDate : todayStr(), 1));
          return;
        case 'Home':
          e.preventDefault();
          weekEdge(false);
          return;
        case 'End':
          e.preventDefault();
          weekEdge(true);
          return;
        case 'Enter':
          e.preventDefault();
          pickDate(ISO_RE.test(activeDate) ? activeDate : todayStr());
          return;
        case 'Escape':
          e.preventDefault();
          e.stopPropagation();
          setOpen(false);
          return;
      }
    }

    switch (e.key) {
      case 't':
      case 'T':
        e.preventDefault();
        applyDate(todayStr());
        return;
      case '+':
      case '=': {
        e.preventDefault();
        const base = ISO_RE.test(value) ? value : todayStr();
        applyDate(shiftDays(base, 1));
        return;
      }
      case '-': {
        // A minus is a shortcut only when the whole input is selected or it
        // is empty; otherwise it is a separator the user is typing.
        const el = e.currentTarget;
        const allSelected = el.value === '' || (el.selectionStart === 0 && el.selectionEnd === el.value.length);
        if (allSelected) {
          e.preventDefault();
          const base = ISO_RE.test(value) ? value : todayStr();
          applyDate(shiftDays(base, -1));
        }
        return;
      }
      case 'ArrowDown':
        if (e.altKey) {
          e.preventDefault();
          setActiveDate(ISO_RE.test(value) ? value : todayStr());
          setOpen(true);
        }
        return;
      case 'Enter':
        // The first Enter takes what was typed; the next one is the form's.
        if (draft === null) return;
        e.preventDefault();
        commit();
        return;
      case 'Tab':
        // Don't swallow Tab: commit the typed value, then let focus move.
        commit();
        return;
    }
  }

  const cls = [
    'ui-datepicker',
    readOnly ? 'is-readonly' : '',
    disabled ? 'is-disabled' : '',
    isInvalid ? 'is-invalid' : '',
    inGrid ? 'is-grid' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const viewBase = ISO_RE.test(activeDate) ? activeDate : todayStr();
  const vm = ISO_RE.exec(viewBase)!;
  const viewYear = Number(vm[1]);
  const viewMonth = Number(vm[2]);
  const grid = buildGrid(viewYear, viewMonth);
  const today = todayStr();
  const activeId = `${gridId}-active`;
  const monthKey = `month.${viewMonth}` as TKey;
  const dayName = new Intl.DateTimeFormat(lang === 'zh' ? 'zh-CN' : 'en-CA', { dateStyle: 'long', timeZone: 'UTC' });
  const weeks = [0, 1, 2, 3, 4, 5].map((w) => grid.slice(w * 7, w * 7 + 7));

  return (
    <>
      <div className="ui-datepicker-anchor" ref={rootRef}>
        <input
          id={id}
          ref={inputRef}
          type="text"
          inputMode="numeric"
          className={cls}
          value={display}
          placeholder="YYYY-MM-DD"
          required={required}
          role="combobox"
          aria-autocomplete="none"
          readOnly={readOnly}
          disabled={disabled}
          aria-invalid={isInvalid || undefined}
          aria-label={ariaLabel}
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-controls={open ? gridId : undefined}
          aria-activedescendant={open ? activeId : undefined}
          aria-describedby={error ? errorId : undefined}
          onChange={handleChange}
          onFocus={handleFocus}
          onMouseDown={handleMouseDown}
          onBlur={() => {
            commit();
            setOpen(false);
          }}
          onKeyDown={handleKeyDown}
        />
        <button
          type="button"
          className="ui-datepicker-affix"
          tabIndex={-1}
          aria-label={t('ui.date.openCalendar')}
          disabled={disabled || readOnly}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => {
            if (open) {
              setOpen(false);
            } else {
              setActiveDate(ISO_RE.test(value) ? value : todayStr());
              setOpen(true);
            }
            inputRef.current?.focus();
          }}
        >
          <Calendar aria-hidden="true" />
        </button>
        {error && !inGrid && <span id={errorId} className="ui-datepicker-error" role="alert">{errorText}</span>}
      </div>
      {open && pos && createPortal(
        <div
          role="dialog"
          aria-label={t('ui.date.openCalendar')}
          className="ui-datepicker-panel"
          style={{ position: 'fixed', top: pos.top, bottom: pos.bottom, left: pos.left, width: pos.width }}
          onMouseDown={(e) => e.preventDefault()}
        >
          <div className="ui-datepicker-head">
            <button
              type="button"
              className="ui-datepicker-nav"
              aria-label={t('ui.date.prevMonth')}
              onClick={() => setActiveDate(addMonths(viewBase, -1))}
            >
              ‹
            </button>
            <span className="ui-datepicker-title">{t(monthKey)} {viewYear}</span>
            <button
              type="button"
              className="ui-datepicker-nav"
              aria-label={t('ui.date.nextMonth')}
              onClick={() => setActiveDate(addMonths(viewBase, 1))}
            >
              ›
            </button>
          </div>
          <div className="ui-datepicker-weekdays" aria-hidden="true">
            {WEEKDAY_KEYS.map((k) => <span key={k}>{t(k)}</span>)}
          </div>
          <div id={gridId} className="ui-datepicker-grid" role="grid" aria-label={`${t(monthKey)} ${viewYear}`}>
            {weeks.map((week) => <div key={week[0]} className="ui-datepicker-week" role="row">{week.map((cell) => {
              const outside = Number(cell.slice(5, 7)) !== viewMonth;
              const isToday = cell === today;
              const isSelected = cell === value;
              const isActive = cell === activeDate;
              return (
                <button
                  key={cell}
                  type="button"
                  id={isActive ? activeId : undefined}
                  role="gridcell"
                  aria-selected={isSelected}
                  aria-label={dayName.format(new Date(`${cell}T00:00:00Z`))}
                  tabIndex={-1}
                  className={[
                    'ui-datepicker-cell',
                    outside ? 'is-outside' : '',
                    isToday ? 'is-today' : '',
                    isSelected ? 'is-selected' : '',
                    isActive ? 'is-active' : '',
                  ].filter(Boolean).join(' ')}
                  onClick={() => pickDate(cell)}
                >
                  {Number(cell.slice(8, 10))}
                </button>
              );
            })}</div>)}
          </div>
          <div className="ui-datepicker-foot">
            <button type="button" className="ui-datepicker-today" onClick={() => pickDate(today)}>
              {t('ui.date.today')}
            </button>
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}
