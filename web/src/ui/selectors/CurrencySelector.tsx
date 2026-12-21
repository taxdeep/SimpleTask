import { type KeyboardEventHandler } from 'react';
import { currencyOptions, normCurrency } from '../../lib/currencies';
import { Combobox } from '../Combobox';

export interface CurrencySelectorProps {
  value: string;
  onChange: (value: string) => void;
  /** Restrict suggestions to these codes; otherwise all known currencies. */
  allowed?: string[];
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  inGrid?: boolean;
  ariaLabel?: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
}

const MENU_MIN_WIDTH = 280;

/**
 * C-CURRENCY. C-COMBOBOX in free-text mode: any three-letter ISO code can be
 * typed, with `normCurrency()` applied on every keystroke (uppercase, A–Z
 * only, max 3 chars). Whether the code is in the allowed list is decided by
 * the backend, so the list is only a suggestion source.
 */
export function CurrencySelector({
  value,
  onChange,
  allowed,
  readOnly = false,
  disabled = false,
  invalid = false,
  inGrid = false,
  ariaLabel,
  onKeyDown,
}: CurrencySelectorProps) {
  const opts = allowed ? allowed.map((c) => ({ value: c, label: c })) : currencyOptions;
  return (
    <Combobox
      value={value}
      onChange={(v) => onChange(normCurrency(v))}
      options={opts}
      freeText
      readOnly={readOnly}
      disabled={disabled}
      invalid={invalid}
      inGrid={inGrid}
      ariaLabel={ariaLabel}
      onKeyDown={onKeyDown}
      menuMinWidth={MENU_MIN_WIDTH}
    />
  );
}
