import { Button } from './Button';
import { useLang } from '../lib/i18n';

export type EmptyKind = 'none' | 'filtered';

export interface EmptyStateProps {
  kind: EmptyKind;
  title: string;
  description?: string;
  action?: { label: string; onClick: () => void };
  inline?: boolean;
}

/** C-EMPTY (components/07). No illustration, no large icon or title. */
export function EmptyState({ kind, title, description, action, inline = false }: EmptyStateProps) {
  const { t } = useLang();
  const text = kind === 'filtered' ? t('ui.empty.filtered') : title;
  const actionLabel = kind === 'filtered' ? t('search.clear') : action?.label;

  return (
    <div className={`ui-empty${inline ? ' ui-empty--inline' : ''}`}>
      <div className="ui-empty-title">{text}</div>
      {description && !inline && <div className="ui-empty-description">{description}</div>}
      {action && actionLabel && !inline && (
        <Button variant="secondary" size="sm" onClick={action.onClick}>{actionLabel}</Button>
      )}
    </div>
  );
}
