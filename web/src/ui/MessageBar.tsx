import { useState, type KeyboardEventHandler, type ReactNode } from 'react';
import { AlertTriangle, Info, X, XCircle } from 'lucide-react';
import { Button } from './Button';
import { IconButton } from './IconButton';
import { useLang } from '../lib/i18n';

export type MessageTone = 'error' | 'warning' | 'info';

export interface MessageBarProps {
  tone: MessageTone;
  children: ReactNode;
  action?: { label: string; onClick: () => void };
  /** error defaults to true; warning / info default to false (item 12). */
  dismissible?: boolean;
  onDismiss?: () => void;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
}

const ICONS = { error: XCircle, warning: AlertTriangle, info: Info } as const;

/**
 * C-MESSAGEBAR (components/07). Persistent page-level feedback: errors,
 * warnings and info. Success belongs in Toast, never here (UI-FB-001/002).
 */
export function MessageBar({
  tone,
  children,
  action,
  dismissible,
  onDismiss,
  onKeyDown,
}: MessageBarProps) {
  const { t } = useLang();
  const [visible, setVisible] = useState(true);
  if (!visible) return null;
  const canDismiss = dismissible ?? tone === 'error';
  const Icon = ICONS[tone];

  function dismiss() {
    setVisible(false);
    onDismiss?.();
  }

  return (
    <div
      className={`ui-messagebar ui-messagebar--${tone}`}
      role={tone === 'error' ? 'alert' : 'status'}
      onKeyDown={onKeyDown}
    >
      <Icon className="ui-messagebar-icon" aria-hidden="true" />
      <div className="ui-messagebar-text">{children}</div>
      {action && <Button variant="link" onClick={action.onClick}>{action.label}</Button>}
      {canDismiss && <IconButton icon={X} label={t('action.close')} onClick={dismiss} />}
    </div>
  );
}
