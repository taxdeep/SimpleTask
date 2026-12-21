import { useEffect, useState, type ReactNode } from 'react';
import { Loader2 } from 'lucide-react';
import { useLang } from '../lib/i18n';

export type LoadingVariant = 'skeleton-table' | 'center' | 'bar' | 'inline';

export interface LoadingColumn {
  key: string;
  label: ReactNode;
  width?: string | number;
}

export interface LoadingProps {
  variant: LoadingVariant;
  /** Real column definitions for skeleton-table (item 12). */
  columns?: LoadingColumn[];
  /** Optional text; inline shows it only when provided, center defaults to
   *  the shared loading key. */
  label?: string;
}

const DELAY_MS = 200;
const SLOW_MS = 10000;
const SKELETON_ROWS = 8;

/** C-LOADING (components/07). Four variants only; never a blocking overlay. */
export function Loading({ variant, columns, label }: LoadingProps) {
  const { t } = useLang();
  const [displayed, setDisplayed] = useState(variant === 'inline');
  const [slow, setSlow] = useState(false);

  useEffect(() => {
    if (variant === 'inline') {
      setDisplayed(true);
      return undefined;
    }
    const timer = window.setTimeout(() => setDisplayed(true), DELAY_MS);
    return () => clearTimeout(timer);
  }, [variant]);

  useEffect(() => {
    if (variant !== 'center' || !displayed) return;
    const timer = window.setTimeout(() => setSlow(true), SLOW_MS);
    return () => clearTimeout(timer);
  }, [variant, displayed]);

  if (!displayed) return null;

  if (variant === 'bar') {
    return (
      <div className="ui-loading-bar" aria-busy="true">
        <span className="ui-loading-bar-track" />
      </div>
    );
  }

  if (variant === 'inline') {
    return (
      <span className="ui-loading-inline" aria-busy="true" role="status">
        <Loader2 aria-hidden="true" />
        {label && <span>{label}</span>}
      </span>
    );
  }

  if (variant === 'center') {
    return (
      <div className="ui-loading-center" aria-busy="true" role="status">
        <Loader2 aria-hidden="true" />
        <span>{slow ? t('ui.loading.slow') : (label ?? t('common.loading'))}</span>
      </div>
    );
  }

  const cols = columns?.length ? columns : [{ key: '_placeholder', label: '', width: undefined }];
  return (
    <table className="ui-loading-skeleton" aria-busy="true">
      <thead>
        <tr>
          {cols.map((col) => (
            <th key={col.key} style={col.width !== undefined ? { width: col.width } : undefined}>
              {col.label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {Array.from({ length: SKELETON_ROWS }, (_, row) => (
          <tr key={row}>
            {cols.map((col) => (
              <td key={col.key}>
                <span className="ui-loading-skeleton-bar" />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
