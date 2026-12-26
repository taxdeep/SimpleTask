import { useLang } from '../lib/i18n';
import { MessageBar } from '../ui';

/** Somebody else saved first. What was typed stays until the user takes theirs. */
export default function EditConflict({ onLoad }: { onLoad: () => void }) {
  const { t } = useLang();
  return (
    <div className="notice-gap">
      <MessageBar tone="warning" action={{ label: t('conflict.load'), onClick: onLoad }}>
        {t('conflict.changed')} {t('conflict.kept')}
      </MessageBar>
    </div>
  );
}
