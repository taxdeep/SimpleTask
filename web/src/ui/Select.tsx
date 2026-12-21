import { useEffect, useId, useRef, useState, type KeyboardEvent, type KeyboardEventHandler } from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { usePopover } from './popover';

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectProps {
  value: string;
  onChange: (value: string) => void;
  options: SelectOption[];
  placeholder?: string;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  ariaLabel?: string;
  onKeyDown?: KeyboardEventHandler<HTMLButtonElement>;
  id?: string;
}

const SELECT_MIN_WIDTH = 160;

/**
 * C-SELECT. Self-drawn combobox button + portal listbox (never a native
 * select). DOM focus stays on the trigger; the highlighted option is tracked
 * with aria-activedescendant. Letter keys change the value directly while
 * closed (item 8); read-only can focus but cannot open.
 */
export function Select({
  value,
  onChange,
  options,
  placeholder,
  readOnly = false,
  disabled = false,
  invalid = false,
  ariaLabel,
  onKeyDown,
  id,
}: SelectProps) {
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const listId = useId();
  const buttonRef = useRef<HTMLButtonElement>(null);
  const anchorRef = useRef<HTMLDivElement>(null);
  const pos = usePopover(open, anchorRef, SELECT_MIN_WIDTH);

  const selectedIndex = options.findIndex((option) => option.value === value);
  const selected = selectedIndex >= 0 ? options[selectedIndex] : undefined;
  const enabledIndexes = options
    .map((option, index) => (option.disabled ? -1 : index))
    .filter((index) => index >= 0);

  const close = () => {
    setOpen(false);
    buttonRef.current?.focus();
  };

  const openMenu = () => {
    if (disabled || readOnly || !enabledIndexes.length) return;
    setActiveIndex(selectedIndex >= 0 && !options[selectedIndex].disabled ? selectedIndex : enabledIndexes[0]);
    setOpen(true);
  };

  const pick = (index: number) => {
    const option = options[index];
    if (!option || option.disabled) return;
    onChange(option.value);
    close();
  };

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (anchorRef.current?.contains(e.target as Node)) return;
      close();
    };
    document.addEventListener('pointerdown', onDown);
    return () => document.removeEventListener('pointerdown', onDown);
  }, [open]);

  const move = (delta: number) => {
    if (!enabledIndexes.length) return;
    const at = enabledIndexes.indexOf(activeIndex);
    const base = at < 0 ? 0 : at;
    const next = (base + delta + enabledIndexes.length) % enabledIndexes.length;
    setActiveIndex(enabledIndexes[next]);
  };

  const jumpToLetter = (key: string) => {
    const found = options.findIndex(
      (option) => !option.disabled && option.label.toLowerCase().startsWith(key.toLowerCase()),
    );
    if (found >= 0) return found;
    return -1;
  };

  const handleKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (disabled) return;

    if (!open) {
      const opens = e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown' || e.key === 'ArrowUp' || (e.altKey && e.key === 'ArrowDown');
      if (opens && !readOnly) {
        e.preventDefault();
        openMenu();
        return;
      }
      if (/^[a-zA-Z]$/.test(e.key) && !readOnly) {
        const found = jumpToLetter(e.key);
        if (found >= 0) {
          e.preventDefault();
          pick(found);
        }
      }
      return;
    }

    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        move(1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        move(-1);
        break;
      case 'Home':
        e.preventDefault();
        if (enabledIndexes.length) setActiveIndex(enabledIndexes[0]);
        break;
      case 'End':
        e.preventDefault();
        if (enabledIndexes.length) setActiveIndex(enabledIndexes[enabledIndexes.length - 1]);
        break;
      case 'Enter':
      case ' ':
        e.preventDefault();
        pick(activeIndex);
        break;
      case 'Tab':
        if (enabledIndexes.includes(activeIndex)) pick(activeIndex);
        else close();
        break;
      case 'Escape':
        e.preventDefault();
        close();
        break;
      default:
        if (/^[a-zA-Z]$/.test(e.key)) {
          const found = jumpToLetter(e.key);
          if (found >= 0) setActiveIndex(found);
        }
    }
  };

  const cls = [
    'ui-select',
    readOnly ? 'is-readonly' : '',
    disabled ? 'is-disabled' : '',
    invalid ? 'is-invalid' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div className="ui-select" ref={anchorRef}>
      <button
        ref={buttonRef}
        id={id}
        type="button"
        className={cls}
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-activedescendant={open ? `${listId}-${activeIndex}` : undefined}
        aria-invalid={invalid || undefined}
        aria-label={ariaLabel}
        disabled={disabled}
        onClick={() => (open ? close() : openMenu())}
        onKeyDown={handleKey}
      >
        <span className={selected ? 'ui-select-value' : 'ui-select-value is-placeholder'}>
          {selected ? selected.label : placeholder ?? ''}
        </span>
        <ChevronDown className="ui-select-chevron" aria-hidden="true" />
      </button>
      {open && pos && createPortal(
        <ul
          id={listId}
          className="ui-select-list"
          role="listbox"
          style={{
            position: 'fixed',
            top: pos.top,
            bottom: pos.bottom,
            left: pos.left,
            width: pos.width,
          }}
        >
          {options.map((option, index) => {
            const isSelected = option.value === value;
            const optionCls = [
              'ui-select-option',
              index === activeIndex ? 'is-active' : '',
              option.disabled ? 'is-disabled' : '',
            ]
              .filter(Boolean)
              .join(' ');
            return (
              <li
                key={option.value}
                id={`${listId}-${index}`}
                className={optionCls}
                role="option"
                aria-selected={isSelected}
                aria-disabled={option.disabled || undefined}
                onMouseEnter={() => {
                  if (!option.disabled) setActiveIndex(index);
                }}
                onClick={() => pick(index)}
              >
                <span className="ui-select-check">{isSelected ? <Check /> : null}</span>
                <span className="ui-select-option-label">{option.label}</span>
              </li>
            );
          })}
        </ul>,
        document.body,
      )}
    </div>
  );
}
