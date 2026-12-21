import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type ClipboardEvent,
  type FocusEvent,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type MouseEvent,
} from 'react';
import { useLang } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';

export interface MoneyInputProps {
  /** Normalised decimal string, or ''. */
  value: string;
  onChange: (value: string) => void;
  minDecimals?: number;
  /** Default 2; 4 for a unit-price column. */
  maxDecimals?: number;
  allowNegative?: boolean;
  /** Direction columns: a submitted zero becomes '' so the cell shows blank. */
  zeroAsEmpty?: boolean;
  /** Calculated (UI-STATE-003): read-only with the calculated background. */
  calculated?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  placeholder?: string;
  ariaLabel?: string;
  /** Grid cell editor: no border/radius/background (05 §B.6). */
  inGrid?: boolean;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  id?: string;
}

type MoneyError = 'invalid' | 'tooManyDecimals' | 'tooLarge' | 'negative';

type ParseOutcome =
  | { ok: true; value: string }
  | { ok: false; reason: MoneyError };

const CURRENCY_MARKS = /[,\s$¥€£]/g;
const MAX_INT_DIGITS = 13;
// fmtUnits works on the 1/10000 scale of lib/money.ts, so at most 4 decimals.
const FORMAT_SCALE = 4;

function decimalCount(s: string): number {
  const dot = s.indexOf('.');
  return dot === -1 ? 0 : s.length - dot - 1;
}

/** Strip redundant leading zeros while keeping the fractional digits verbatim. */
function normalise(s: string): string {
  const neg = s.startsWith('-');
  const body = neg ? s.slice(1) : s;
  const dot = body.indexOf('.');
  const int = (dot === -1 ? body : body.slice(0, dot)).replace(/^0+(?=\d)/, '') || '0';
  const frac = dot === -1 ? null : body.slice(dot + 1);
  return (neg ? '-' : '') + int + (frac !== null ? '.' + frac : '');
}

/**
 * Parse per component spec 03 C-MONEY item 10: trim, drop separators and
 * currency marks, treat (x) as -x, then require ^-?\d*\.?\d*$ with at least
 * one digit. Never rounds or truncates fractional digits.
 */
function parseMoney(
  raw: string,
  maxDecimals: number,
  allowNegative: boolean,
  zeroAsEmpty: boolean,
): ParseOutcome {
  let s = raw.trim().replace(CURRENCY_MARKS, '');
  if (/^\(.*\)$/.test(s)) s = `-${s.slice(1, -1)}`;
  if (s === '') return { ok: true, value: '' };
  if (!/^-?\d*\.?\d*$/.test(s) || !/\d/.test(s)) {
    return { ok: false, reason: 'invalid' };
  }
  const norm = normalise(s);
  const dot = norm.indexOf('.');
  const intPart = (dot === -1 ? norm : norm.slice(0, dot)).replace('-', '');
  const intDigits = intPart === '0' ? 0 : intPart.length;
  if (decimalCount(norm) > maxDecimals) return { ok: false, reason: 'tooManyDecimals' };
  if (intDigits > MAX_INT_DIGITS) return { ok: false, reason: 'tooLarge' };
  if (norm.startsWith('-') && !allowNegative) return { ok: false, reason: 'negative' };
  if (zeroAsEmpty && toUnits(norm) === 0n) return { ok: true, value: '' };
  return { ok: true, value: norm };
}

/** Only the characters item 8 allows; '-' only first and only when allowed. */
function filterTyped(next: string, allowNegative: boolean): string {
  let out = '';
  for (const ch of next) {
    if (/[0-9.,]/.test(ch)) out += ch;
    else if (ch === '-' && allowNegative && out === '') out += ch;
  }
  return out;
}

/**
 * C-MONEY. Controlled decimal input that shows the raw value while focused and
 * a thousands-separated formatted value when blurred. Typed characters are
 * filtered (item 8); pasted text goes through the full parse (item 10). An
 * invalid entry keeps the raw text visible and marks the control invalid
 * without calling onChange.
 */
export function MoneyInput({
  value,
  onChange,
  minDecimals = 2,
  maxDecimals = 2,
  allowNegative = false,
  zeroAsEmpty = false,
  calculated = false,
  readOnly = false,
  disabled = false,
  invalid = false,
  placeholder,
  ariaLabel,
  inGrid = false,
  onKeyDown,
  id,
}: MoneyInputProps) {
  const { t } = useLang();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState<MoneyError | null>(null);

  useEffect(() => {
    setDraft(null);
    setError(null);
  }, [value]);

  const isReadOnly = readOnly || calculated;
  const isInvalid = invalid || error !== null;
  const errorText =
    error === 'tooManyDecimals'
      ? t('ui.money.tooManyDecimals').replace('{n}', String(maxDecimals))
      : error === 'tooLarge'
        ? t('ui.money.tooLarge')
        : error === 'negative'
          ? t('ui.money.negative')
          : t('ui.money.invalid');

  const digits = Math.min(
    FORMAT_SCALE,
    Math.max(minDecimals, Math.min(decimalCount(value), maxDecimals)),
  );
  const formatted = value === '' ? '' : fmtUnits(toUnits(value), digits);
  const display = draft ?? formatted;

  function commit(raw: string) {
    const result = parseMoney(raw, maxDecimals, allowNegative, zeroAsEmpty);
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
    setDraft(filterTyped(e.target.value, allowNegative));
    if (error) setError(null);
  }

  function handlePaste(e: ClipboardEvent<HTMLInputElement>) {
    e.preventDefault();
    if (disabled || isReadOnly) return;
    const raw = e.clipboardData.getData('text');
    const result = parseMoney(raw, maxDecimals, allowNegative, zeroAsEmpty);
    if (result.ok) {
      setError(null);
      // Still focused after a paste, so keep showing the raw (unformatted) value.
      setDraft(result.value === '' ? null : result.value);
      if (result.value !== value) onChange(result.value);
    } else {
      setDraft(raw);
      setError(result.reason);
    }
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
      // Don't swallow Tab: commit, then let focus move.
      if (e.key === 'Enter') e.preventDefault();
      if (draft !== null) commit(draft);
    }
  }

  const cls = [
    'ui-moneyinput',
    calculated ? 'is-calculated' : '',
    readOnly ? 'is-readonly' : '',
    disabled ? 'is-disabled' : '',
    isInvalid ? 'is-invalid' : '',
    inGrid ? 'is-grid' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <input
      id={id}
      ref={inputRef}
      type="text"
      inputMode="decimal"
      className={cls}
      value={display}
      placeholder={placeholder}
      readOnly={isReadOnly}
      disabled={disabled}
      aria-invalid={isInvalid || undefined}
      aria-label={ariaLabel}
      title={error ? errorText : undefined}
      onChange={handleChange}
      onPaste={handlePaste}
      onFocus={handleFocus}
      onMouseDown={handleMouseDown}
      onBlur={() => {
        if (draft !== null) commit(draft);
      }}
      onKeyDown={handleKeyDown}
    />
  );
}
