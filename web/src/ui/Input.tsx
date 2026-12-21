import {
  useRef,
  type ChangeEvent,
  type FocusEvent,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type MouseEvent,
} from 'react';

export type InputType = 'text' | 'password' | 'email' | 'int';

export interface InputProps {
  value: string;
  onChange: (value: string) => void;
  type?: InputType;
  maxLength?: number;
  placeholder?: string;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  autoFocus?: boolean;
  align?: 'left' | 'right';
  ariaLabel?: string;
  onEnter?: () => void;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement & HTMLTextAreaElement>;
  /** 2–4 renders a textarea (C-INPUT item 5). */
  rows?: number;
  allowNegative?: boolean;
  id?: string;
}

/** Strip characters an int field never accepts, keeping an optional leading '-'. */
function sanitizeInt(raw: string, allowNegative: boolean): string {
  const digits = raw.replace(/[^0-9]/g, '');
  if (allowNegative && raw.startsWith('-') && digits) return `-${digits}`;
  return digits;
}

function stripLeadingZeros(raw: string): string {
  return /^-[0-9]+$|^[0-9]+$/.test(raw) ? raw.replace(/^([-]?)0+(?=[0-9])/, '$1') : raw;
}

/**
 * C-INPUT. Controlled single-line text field (text/password/email/int) with
 * the multiline textarea form. Focus selects all text; a first mouse click
 * also selects while a second click places the caret (item 7 / UI-INPUT-003).
 */
export function Input({
  value,
  onChange,
  type = 'text',
  maxLength,
  placeholder,
  readOnly = false,
  disabled = false,
  invalid = false,
  autoFocus = false,
  align,
  ariaLabel,
  onEnter,
  onKeyDown,
  rows,
  allowNegative = false,
  id,
}: InputProps) {
  const ref = useRef<HTMLInputElement & HTMLTextAreaElement>(null);
  const multiline = typeof rows === 'number' && rows >= 2 && rows <= 4;
  const resolvedAlign = align ?? (type === 'int' ? 'right' : 'left');

  const cls = [
    'ui-input',
    multiline ? 'ui-input--multiline' : '',
    resolvedAlign === 'right' ? 'ui-input--right' : '',
    invalid ? 'is-invalid' : '',
    disabled ? 'is-disabled' : '',
    readOnly ? 'is-readonly' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const handleChange = (e: ChangeEvent<HTMLInputElement & HTMLTextAreaElement>) => {
    const next = type === 'int' ? sanitizeInt(e.target.value, allowNegative) : e.target.value;
    onChange(next);
  };

  const handleFocus = (e: FocusEvent<HTMLInputElement & HTMLTextAreaElement>) => {
    if (!multiline && !disabled && !readOnly) e.currentTarget.select();
  };

  const handleMouseDown = (e: MouseEvent<HTMLInputElement & HTMLTextAreaElement>) => {
    if (multiline || disabled || readOnly) return;
    if (e.currentTarget === document.activeElement) return;
    e.preventDefault();
    e.currentTarget.focus();
    e.currentTarget.select();
  };

  const handleBlur = () => {
    if (type === 'int' && value !== '' && !readOnly) {
      const stripped = stripLeadingZeros(value);
      if (stripped !== value) onChange(stripped);
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement & HTMLTextAreaElement>) => {
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (e.key !== 'Enter' || !onEnter) return;
    if (multiline) {
      if (e.ctrlKey) {
        e.preventDefault();
        onEnter();
      }
      return;
    }
    e.preventDefault();
    onEnter();
  };

  const shared = {
    id,
    ref,
    className: cls,
    value,
    onChange: handleChange,
    onFocus: handleFocus,
    onMouseDown: handleMouseDown,
    onBlur: handleBlur,
    onKeyDown: handleKeyDown,
    maxLength,
    placeholder,
    readOnly,
    disabled,
    autoFocus,
    'aria-invalid': invalid || undefined,
    'aria-label': ariaLabel,
  };

  if (multiline) {
    return <textarea {...shared} rows={rows} />;
  }

  return <input {...shared} type={type === 'int' ? 'text' : type} inputMode={type === 'int' ? 'numeric' : undefined} />;
}
