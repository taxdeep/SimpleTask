import { useLang } from '../lib/i18n';
import type { Needed } from '../lib/needed';

/** Says that something the form needs could not be loaded, with a way to try again. */
export default function LoadProblem({ of, optional = false }: {
  of: Needed[];
  /** The page can be used without them. */
  optional?: boolean;
}) {
  const { t } = useLang();
  const failed = of.filter((n) => n.error);
  if (failed.length === 0) return null;
  return (
    <div className="error load-problem" role="alert">
      {t(optional ? 'load.partly' : 'load.needed')} {[...new Set(failed.map((n) => n.error))].join(' ')}{' '}
      <button type="button" className="ghost" onClick={() => failed.forEach((n) => n.reload())}>{t('ui.action.retry')}</button>
    </div>
  );
}
