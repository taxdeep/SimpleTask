import type { KeyboardEventHandler, ReactNode } from 'react';
import { Button } from './Button';
import { useLang } from '../lib/i18n';

export interface FilterBarProps {
  children: ReactNode;
  right?: ReactNode;
  shown?: number;
  total?: number;
  /** Presence means at least one filter is active. */
  onClear?: () => void;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
}

/** C-FILTERBAR (components/04). Toolbar content: filters → count → actions. */
export function FilterBar({ children, right, shown, total, onClear, onKeyDown }: FilterBarProps) {
  const { t } = useLang();
  let count: string | null = null;
  if (total !== undefined) {
    count = onClear
      ? t('ui.filter.count')
        .replace('{shown}', String(shown ?? total))
        .replace('{total}', String(total))
      : t('ui.filter.total').replace('{total}', String(total));
  }

  return (
    <div className="ui-filterbar" role="search" onKeyDown={onKeyDown}>
      <div className="ui-filterbar-left">
        {children}
        {onClear && (
          <Button variant="link" onClick={onClear}>{t('search.clear')}</Button>
        )}
      </div>
      <div className="ui-filterbar-spacer" />
      <div className="ui-filterbar-right">
        {count && <span className="ui-filterbar-count">{count}</span>}
        {right}
      </div>
    </div>
  );
}
