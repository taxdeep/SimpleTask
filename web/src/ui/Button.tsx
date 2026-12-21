import type { KeyboardEventHandler, MouseEventHandler, ReactNode } from 'react';
import { Loader2, type LucideIcon } from 'lucide-react';
import { Tooltip } from './Tooltip';

export type ButtonVariant =
  | 'primary'
  | 'secondary'
  | 'ghost'
  | 'danger'
  | 'danger-ghost'
  | 'link';

export interface ButtonProps {
  variant?: ButtonVariant;
  size?: 'md' | 'sm';
  icon?: LucideIcon;
  loading?: boolean;
  disabled?: boolean;
  disabledReason?: string;
  shortcut?: string;
  type?: 'button' | 'submit';
  onClick?: MouseEventHandler<HTMLButtonElement>;
  onKeyDown?: KeyboardEventHandler<HTMLButtonElement>;
  children: ReactNode;
}

/**
 * C-BUTTON. Loading keeps the label and swaps the leading icon for Loader2;
 * clicks are ignored while loading without using the native disabled state
 * (which would grey the button out). Disabled reason / shortcut surface in a
 * Tooltip, which also works on a disabled button via its wrapper <span>.
 */
export function Button({
  variant = 'secondary',
  size = 'md',
  icon: Icon,
  loading = false,
  disabled = false,
  disabledReason,
  shortcut,
  type = 'button',
  onClick,
  onKeyDown,
  children,
}: ButtonProps) {
  const cls = [
    'ui-btn',
    `ui-btn--${variant}`,
    `ui-btn--${size}`,
    loading ? 'is-loading' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const ShownIcon = loading ? Loader2 : Icon;

  const button = (
    <button
      type={type}
      className={cls}
      disabled={disabled}
      aria-busy={loading || undefined}
      onClick={loading ? undefined : onClick}
      onKeyDown={onKeyDown}
    >
      {ShownIcon && <ShownIcon aria-hidden="true" />}
      <span className="ui-btn-label">{children}</span>
    </button>
  );

  const showTip = Boolean((disabled && disabledReason) || shortcut);
  if (!showTip) return button;

  const tipContent =
    disabled && disabledReason
      ? disabledReason
      : typeof children === 'string'
        ? children
        : '';
  return (
    <Tooltip content={tipContent} shortcut={shortcut}>
      {button}
    </Tooltip>
  );
}
