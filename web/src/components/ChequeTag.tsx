import { useLang } from '../lib/i18n';

/** "Cheque 000123" in front of a ledger line's description. */
export default function ChequeTag({ no }: { no?: string }) {
  const { t } = useLang();
  return no ? <span className="chq-tag">{t('cheque.tag').replace('{no}', no)}</span> : null;
}
