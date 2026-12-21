import { useEffect, useRef, type KeyboardEventHandler } from 'react';
import { Check, Minus } from 'lucide-react';

export interface CheckboxProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label?: string;
  indeterminate?: boolean;
  disabled?: boolean;
  ariaLabel?: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
  id?: string;
}

/**
 * C-CHECKBOX. Native checkbox is visually hidden but keeps focus / Space /
 * label semantics; the box is drawn in CSS. Space toggles, Enter does not
 * (item 8). Indeterminate is a DOM-only property, set via ref.
 */
export function Checkbox({
  checked,
  onChange,
  label,
  indeterminate = false,
  disabled = false,
  ariaLabel,
  onKeyDown,
  id,
}: CheckboxProps) {
  const ref = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (ref.current) ref.current.indeterminate = indeterminate;
  }, [indeterminate]);

  const cls = [
    'ui-checkbox',
    checked || indeterminate ? 'is-checked' : '',
    indeterminate ? 'is-indeterminate' : '',
    disabled ? 'is-disabled' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <label className={cls}>
      <input
        ref={ref}
        id={id}
        type="checkbox"
        className="ui-checkbox-input"
        checked={checked}
        disabled={disabled}
        aria-label={ariaLabel ?? label}
        onChange={(e) => onChange(e.target.checked)}
        onKeyDown={onKeyDown}
      />
      <span className="ui-checkbox-box" aria-hidden="true">
        {indeterminate ? <Minus /> : checked ? <Check /> : null}
      </span>
      {label !== undefined && <span className="ui-checkbox-label">{label}</span>}
    </label>
  );
}
