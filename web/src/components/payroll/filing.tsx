import { AlertTriangle, ChevronLeft, ChevronRight, XCircle } from 'lucide-react';
import { useLang, type TKey } from '../../lib/i18n';
import { fmtUnits, toUnits } from '../../lib/money';
import type { FilingIssue } from '../../lib/types';

/** What the tabs that file with the government share. */

export const fmt = (s: string | undefined) => fmtUnits(toUnits(s));
/** A zero amount as an empty input. */
export const text = (s: string) => (s !== '' && Number(s) === 0 ? '' : s);

export function IssueList({ issues }: { issues: FilingIssue[] }) {
  const { t } = useLang();
  if (!issues.length) return null;
  return (
    <ul className="pr-issues">
      {[...issues].sort((a, b) => a.level.localeCompare(b.level)).map((x, i) => (
        <li key={i} className={x.level}>
          {x.level === 'error' ? <XCircle size={14} aria-label={t('filing.error')} /> : <AlertTriangle size={14} aria-label={t('filing.warning')} />}
          <span>{t(`filing.issue.${x.code}` as TKey).replace('{x}', x.detail ?? '')}</span>
        </li>
      ))}
    </ul>
  );
}

export function YearNav({ year, set }: { year: number; set: (y: number) => void }) {
  const { t } = useLang();
  return (
    <span className="pr-year">
      <button className="ghost" type="button" aria-label={t('filing.prevYear')} onClick={() => set(year - 1)}><ChevronLeft size={16} /></button>
      <b>{year}</b>
      <button className="ghost" type="button" aria-label={t('filing.nextYear')} onClick={() => set(year + 1)}><ChevronRight size={16} /></button>
    </span>
  );
}
