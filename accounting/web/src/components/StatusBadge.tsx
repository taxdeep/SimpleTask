import { useLang } from '../lib/i18n';
import { toUnits } from '../lib/money';

/** Invoice / bill status: open, partly settled, settled, void. */
export function DocStatusBadge({ status }: { status: string }) {
  const { t } = useLang();
  switch (status) {
    case 'paid':
      return <span className="badge-ok">{t('status.doc.paid')}</span>;
    case 'partial':
      return <span className="badge-warn">{t('status.doc.partial')}</span>;
    case 'posted':
      return <span className="badge-info">{t('status.doc.posted')}</span>;
    case 'void':
      return <span className="badge-muted">{t('status.void')}</span>;
    default:
      return <span className="badge-muted">{status}</span>;
  }
}

/** Receipt / payment: how much of it is allocated to documents. */
export function AllocStatusBadge({ status, amount, unallocated }: { status: string; amount: string; unallocated: string }) {
  const { t } = useLang();
  if (status === 'void') return <span className="badge-muted">{t('status.void')}</span>;
  const left = toUnits(unallocated);
  if (left <= 0n) return <span className="badge-ok">{t('status.alloc.full')}</span>;
  if (left < toUnits(amount)) return <span className="badge-warn">{t('status.alloc.partial')}</span>;
  return <span className="badge-info">{t('status.alloc.none')}</span>;
}
