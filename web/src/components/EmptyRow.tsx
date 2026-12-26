import { useLang } from '../lib/i18n';
import { EmptyState } from '../ui';

/**
 * The row of a list that has none: still loading, nothing matches (with a
 * button that clears the filter), or nothing yet (with the page's main action).
 */
export default function EmptyRow({ cols, loading = false, onClear, title, action }: {
  cols: number;
  loading?: boolean;
  /** Give this only while the list is filtered. */
  onClear?: () => void;
  title: string;
  action?: { label: string; onClick: () => void };
}) {
  const { t } = useLang();
  return (
    <tr className="empty-row">
      <td colSpan={cols} className="muted">
        {loading ? t('common.loading') : onClear
          ? <EmptyState kind="filtered" title={title} action={{ label: t('search.clear'), onClick: onClear }} />
          : <EmptyState kind="none" title={title} action={action} />}
      </td>
    </tr>
  );
}
