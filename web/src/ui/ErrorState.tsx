import type { KeyboardEventHandler } from 'react';
import { XCircle } from 'lucide-react';
import { Button } from './Button';
import { useLang } from '../lib/i18n';

export interface ErrorStateProps {
  /** Defaults to "Could not load data". */
  title?: string;
  message?: string;
  onRetry: () => void;
  retrying?: boolean;
  inline?: boolean;
  /** 403 / no permission (components/07 item 13). Hides the retry action. */
  forbidden?: boolean;
  /** Somewhere else to go. */
  link?: { label: string; href: string };
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
}

/** C-ERROR (components/07). Region-level load failure, not an operation error. */
export function ErrorState({
  title,
  message,
  onRetry,
  retrying = false,
  inline = false,
  forbidden = false,
  link,
  onKeyDown,
}: ErrorStateProps) {
  const { t } = useLang();
  return (
    <div
      className={`ui-errorstate${inline ? ' ui-errorstate--inline' : ''}`}
      role="alert"
      onKeyDown={onKeyDown}
    >
      <XCircle className="ui-errorstate-icon" aria-hidden="true" />
      <div className="ui-errorstate-content">
        <div className="ui-errorstate-title">
          {title ?? t(forbidden ? 'ui.error.forbidden' : 'ui.error.load')}
        </div>
        {message && <div className="ui-errorstate-message">{message}</div>}
        {!forbidden && (
          <Button variant="secondary" size="sm" loading={retrying} onClick={onRetry}>
            {t('ui.action.retry')}
          </Button>
        )}
        {link && <a className="ui-errorstate-link" href={link.href}>{link.label}</a>}
      </div>
    </div>
  );
}
