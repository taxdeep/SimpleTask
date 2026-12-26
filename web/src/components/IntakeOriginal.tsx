import { useState } from 'react';
import { useLang } from '../lib/i18n';
import { intakeFileURL, type IntakeDoc } from '../lib/intake';
import { getItem, setItem } from '../lib/storage';

const HIDE_KEY = 'citus.intake.hideOriginal';

/** Whether the original is hidden, remembered in this browser. */
export function useHideOriginal(): [boolean, (hide: boolean) => void] {
  const [hide, setHide] = useState(() => getItem(HIDE_KEY) === '1');
  return [hide, (h) => { setItem(HIDE_KEY, h ? '1' : ''); setHide(h); }];
}

/** The uploaded file, beside what was read from it. */
export default function IntakeOriginal({ companyID, doc, page = 1 }: { companyID: string; doc: IntakeDoc; page?: number }) {
  const { t } = useLang();
  const url = intakeFileURL(companyID, doc.id);
  return (
    <aside className="ik-original" aria-label={t('intake.original')}>
      {doc.mime_type === 'application/pdf'
        // The key: a PDF viewer does not follow a change of the page alone.
        ? <iframe key={page} title={t('intake.original')} src={`${url}#page=${page}&view=FitH`} />
        : <a href={url} target="_blank" rel="noreferrer"><img src={url} alt={t('intake.original')} /></a>}
    </aside>
  );
}
