import type { ReactNode } from 'react';
import { useLang } from '../lib/i18n';
import { toUnits } from '../lib/money';

export type BadgeTone = 'success' | 'warning' | 'error' | 'info' | 'neutral';

export interface BadgeProps {
  tone: BadgeTone;
  children: ReactNode;
}

/** C-BADGE (components/05, UI-ACC-040). Non-interactive, no icon or dot. */
export function Badge({ tone, children }: BadgeProps) {
  return <span className={`ui-badge ui-badge--${tone}`}>{children}</span>;
}

/** Invoice / bill status — switch copied from components/StatusBadge.tsx. */
export function DocStatusBadge({ status }: { status: string }) {
  const { t } = useLang();
  switch (status) {
    case 'paid':
      return <Badge tone="success">{t('status.doc.paid')}</Badge>;
    case 'partial':
      return <Badge tone="warning">{t('status.doc.partial')}</Badge>;
    case 'posted':
      return <Badge tone="info">{t('status.doc.posted')}</Badge>;
    case 'void':
      return <Badge tone="neutral">{t('status.void')}</Badge>;
    default:
      return <Badge tone="neutral">{status}</Badge>;
  }
}

/** Receipt / payment — BigInt allocation logic kept identical to the old file. */
export function AllocStatusBadge({ status, amount, unallocated }: { status: string; amount: string; unallocated: string }) {
  const { t } = useLang();
  if (status === 'void') return <Badge tone="neutral">{t('status.void')}</Badge>;
  const left = toUnits(unallocated);
  if (left <= 0n) return <Badge tone="success">{t('status.alloc.full')}</Badge>;
  if (left < toUnits(amount)) return <Badge tone="warning">{t('status.alloc.partial')}</Badge>;
  return <Badge tone="info">{t('status.alloc.none')}</Badge>;
}

/** Accounting period — UI-ACC-040. */
export function PeriodStatusBadge({ status }: { status: string }) {
  const { t } = useLang();
  switch (status) {
    case 'open':
      return <Badge tone="success">{t('period.status.open')}</Badge>;
    case 'locked':
      return <Badge tone="warning">{t('period.status.locked')}</Badge>;
    case 'closed':
      return <Badge tone="neutral">{t('period.status.closed')}</Badge>;
    default:
      return <Badge tone="neutral">{status}</Badge>;
  }
}

/** Employee active / terminated — UI-ACC-040. */
export function ActiveBadge({ status }: { status: string }) {
  const { t } = useLang();
  switch (status) {
    case 'active':
      return <Badge tone="success">{t('payroll.active')}</Badge>;
    case 'terminated':
      return <Badge tone="neutral">{t('payroll.terminated')}</Badge>;
    default:
      return <Badge tone="neutral">{status}</Badge>;
  }
}
