import { useRef, type KeyboardEvent, type KeyboardEventHandler } from 'react';

export interface SegmentOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SegmentedProps {
  value: string;
  onChange: (value: string) => void;
  options: SegmentOption[];
  ariaLabel: string;
  onKeyDown?: KeyboardEventHandler<HTMLButtonElement>;
}

/**
 * C-SEGMENTED. radiogroup with a single tab stop (roving tabindex): the
 * selected segment is tabbable; arrow keys move and apply immediately.
 * Each segment carries a hidden bold "ghost" of its label so the 600 weight
 * of the selected state cannot change the group's width (item 15 ③).
 */
export function Segmented({ value, onChange, options, ariaLabel, onKeyDown }: SegmentedProps) {
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  const selectedIndex = options.findIndex((option) => option.value === value);
  // Keep exactly one tab stop: the selected segment, or the first enabled one
  // when the value is empty / points at a disabled option (UI-CMP-003).
  const tabbableIndex =
    selectedIndex >= 0 && !options[selectedIndex].disabled
      ? selectedIndex
      : options.findIndex((option) => !option.disabled);

  const selectIndex = (index: number) => {
    const option = options[index];
    if (!option || option.disabled) return;
    onChange(option.value);
    refs.current[index]?.focus();
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLButtonElement>, index: number) => {
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    const delta = e.key === 'ArrowRight' ? 1 : -1;
    for (let step = 1; step <= options.length; step++) {
      const next = (index + delta * step + options.length * 2) % options.length;
      if (!options[next].disabled) {
        selectIndex(next);
        return;
      }
    }
  };

  return (
    <div className="ui-segmented" role="radiogroup" aria-label={ariaLabel}>
      {options.map((option, index) => {
        const selected = option.value === value;
        return (
          <button
            key={option.value}
            ref={(el) => {
              refs.current[index] = el;
            }}
            type="button"
            role="radio"
            aria-checked={selected}
            className={`ui-segmented-item${selected ? ' is-selected' : ''}`}
            data-label={option.label}
            tabIndex={index === tabbableIndex ? 0 : -1}
            disabled={option.disabled}
            onClick={() => selectIndex(index)}
            onKeyDown={(e) => handleKeyDown(e, index)}
          >
            <span className="ui-segmented-label">{option.label}</span>
          </button>
        );
      })}
    </div>
  );
}
