import type { KeyboardEventHandler, MouseEventHandler } from 'react';
import { Loader2, type LucideIcon } from 'lucide-react';
import { Tooltip } from './Tooltip';

export interface IconButtonProps {
  icon: LucideIcon;
  label: string;
  variant?: 'ghost' | 'danger-ghost';
  size?: 'md' | 'sm';
  loading?: boolean;
  disabled?: boolean;
  disabledReason?: string;
  shortcut?: string;
  onClick?: MouseEventHandler<HTMLButtonElement>;
  onKeyDown?: KeyboardEventHandler<HTMLButtonElement>;
}

/**
 * C-ICONBUTTON. Square icon-only action; label is required (also used as the
 * aria-label and Tooltip text). Loading swaps the glyph for a spinning Loader2.
 */
export function IconButton({
  icon: Icon,
  label,
  variant = 'ghost',
  size = 'md',
  loading = false,
  disabled = false,
  disabledReason,
  shortcut,
  onClick,
  onKeyDown,
}: IconButtonProps) {
  const cls = [
    'ui-iconbtn',
    `ui-iconbtn--${variant}`,
    `ui-iconbtn--${size}`,
    loading ? 'is-loading' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const ShownIcon = loading ? Loader2 : Icon;

  const button = (
    <button
      type="button"
      className={cls}
      aria-label={label}
      disabled={disabled}
      aria-busy={loading || undefined}
      onClick={loading ? undefined : onClick}
      onKeyDown={onKeyDown}
    >
      <ShownIcon aria-hidden="true" />
    </button>
  );

  const tipContent = disabled && disabledReason ? disabledReason : label;
  return (
    <Tooltip content={tipContent} shortcut={shortcut}>
      {button}
    </Tooltip>
  );
}
