import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FocusEvent,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type MouseEvent,
} from 'react';
import { useLang } from '../lib/i18n';

export interface RateInputProps {
  /** Normalised decimal string, or ''. */
  value: string;
  onChange: (value: string) => void;
  /** Direction note (UI-ACC-012); the note is hidden inside a grid. */
  foreignCurrency?: string;
  baseCurrency?: string;
  /** Calculated (UI-STATE-003): read-only with the calculated background. */
  calculated?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  inGrid?: boolean;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  id?: string;
}

type RateError = 'positive' | 'tooManyDecimals' | 'tooLarge';

type ParseOutcome =
  | { ok: true; value: string }
  | { ok: false; reason: RateError };

const MAX_RATE_DECIMALS = 10;
const MAX_RATE_INT_DIGITS = 6;
const MIN_SHOWN_DECIMALS = 4;

function decimalCount(s: string): number {
  const dot = s.indexOf('.');
  return dot === -1 ? 0 : s.length - dot - 1;
}

/** Strip redundant leading zeros, keeping the fractional digits verbatim. */
function normalise(s: string): string {
  const dot = s.indexOf('.');
  const int = (dot === -1 ? s : s.slice(0, dot)).replace(/^0+(?=\d)/, '') || '0';
  const frac = dot === -1 ? null : s.slice(dot + 1);
  return int + (frac !== null ? '.' + frac : '');
}

/**
 * Parse per component spec 03 C-RATE item 10. '+' and '-' are never allowed
 * (item 8 only permits 0-9 and '.'). Never truncates or rounds the input.
 */
function parseRate(raw: string): ParseOutcome {
  const s = raw.trim();
  if (s === '') return { ok: true, value: '' };
  if (!/^\d*\.?\d*$/.test(s) || !/\d/.test(s)) {
    // No dedicated copy for a malformed shape; the "must be > 0" message is
    // the closest of the three item-10 messages. Typed text is filtered so
    // this branch is only a defensive fallback for pasted content.
    return { ok: false, reason: 'positive' };
  }
  const norm = normalise(s);
  const dot = norm.indexOf('.');
  const intPart = dot === -1 ? norm : norm.slice(0, dot);
  if (intPart.length > MAX_RATE_INT_DIGITS) return { ok: false, reason: 'tooLarge' };
  if (decimalCount(norm) > MAX_RATE_DECIMALS) return { ok: false, reason: 'tooManyDecimals' };
  if (/^0*\.?0*$/.test(norm)) return { ok: false, reason: 'positive' };
  return { ok: true, value: norm };
}

/**
 * Display form (item 10): 4..10 decimals, trailing zeros after the 4th are
 * dropped, no thousands separators. Pure string formatting — no arithmetic,
 * so a 10-decimal rate is never truncated (UI-ACC-013).
 */
function formatRate(value: string): string {
  if (value === '') return '';
  const dot = value.indexOf('.');
  const int = dot === -1 ? value : value.slice(0, dot);
  let frac = dot === -1 ? '' : value.slice(dot + 1);
  if (frac.length < MIN_SHOWN_DECIMALS) {
    frac = frac.padEnd(MIN_SHOWN_DECIMALS, '0');
  } else if (frac.length > MIN_SHOWN_DECIMALS) {
    frac = frac.slice(0, MIN_SHOWN_DECIMALS) + frac.slice(MIN_SHOWN_DECIMALS).replace(/0+$/, '');
  }
  return `${int}.${frac}`;
}

/** Only the characters item 8 allows: 0-9 and '.'. */
function filterTyped(next: string): string {
  return next.replace(/[^0-9.]/g, '');
}

/**
 * C-RATE. Controlled exchange-rate input. Shows the raw value while focused
 * and the 4..10-decimal display form when blurred. When the line currency is
 * the base currency the value is fixed to 1 and the control is read-only
 * (item 6); the direction note "1 {f} = ? {b}" is shown outside a grid.
 */
export function RateInput({
  value,
  onChange,
  foreignCurrency,
  baseCurrency,
  calculated = false,
  readOnly = false,
  disabled = false,
  invalid = false,
  inGrid = false,
  onKeyDown,
  id,
}: RateInputProps) {
  const { t } = useLang();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState<RateError | null>(null);

  useEffect(() => {
    setDraft(null);
    setError(null);
  }, [value]);

  const isBase = !!foreignCurrency && !!baseCurrency && foreignCurrency === baseCurrency;
  const isReadOnly = readOnly || calculated || isBase;
  const isInvalid = invalid || error !== null;
  const errorText =
    error === 'tooManyDecimals'
      ? t('ui.rate.tooManyDecimals')
      : error === 'tooLarge'
        ? t('ui.rate.tooLarge')
        : t('ui.rate.positive');

  const formatted = isBase ? formatRate('1') : formatRate(value);
  const display = draft ?? formatted;

  function commit(raw: string) {
    const result = parseRate(raw);
    if (result.ok) {
      setDraft(null);
      setError(null);
      if (result.value !== value) onChange(result.value);
    } else {
      setDraft(raw);
      setError(result.reason);
    }
  }

  function handleChange(e: ChangeEvent<HTMLInputElement>) {
    setDraft(filterTyped(e.target.value));
    if (error) setError(null);
  }

  function handleFocus(e: FocusEvent<HTMLInputElement>) {
    if (disabled || isReadOnly) return;
    setDraft(value);
    e.currentTarget.select();
  }

  function handleMouseDown(e: MouseEvent<HTMLInputElement>) {
    if (disabled || isReadOnly) return;
    if (e.currentTarget === document.activeElement) return;
    e.preventDefault();
    e.currentTarget.focus();
    e.currentTarget.select();
  }

  function handleKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    // Caller handler wins: preventDefault short-circuits internal logic.
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (disabled || isReadOnly) return;
    if (e.key === 'Enter' || e.key === 'Tab') {
      if (e.key === 'Enter') e.preventDefault();
      if (draft !== null) commit(draft);
    }
  }

  const cls = [
    'ui-rateinput',
    calculated || isBase ? 'is-calculated' : '',
    readOnly ? 'is-readonly' : '',
    disabled ? 'is-disabled' : '',
    isInvalid ? 'is-invalid' : '',
    inGrid ? 'is-grid' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const showDirection = !inGrid && !!foreignCurrency && !!baseCurrency;

  return (
    <span className="ui-rateinput-host">
      <input
        id={id}
        ref={inputRef}
        type="text"
        inputMode="decimal"
        className={cls}
        value={display}
        readOnly={isReadOnly}
        disabled={disabled}
        aria-invalid={isInvalid || undefined}
        aria-label={showDirection ? t('ui.rate.direction').replace('{f}', foreignCurrency!).replace('{b}', baseCurrency!) : undefined}
        title={error ? errorText : undefined}
        onChange={handleChange}
        onFocus={handleFocus}
        onMouseDown={handleMouseDown}
        onBlur={() => {
          if (draft !== null) commit(draft);
        }}
        onKeyDown={handleKeyDown}
      />
      {showDirection && (
        <span className="ui-rateinput-direction">
          {t('ui.rate.direction').replace('{f}', foreignCurrency!).replace('{b}', baseCurrency!)}
        </span>
      )}
    </span>
  );
}
