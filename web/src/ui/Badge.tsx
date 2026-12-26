import type { ReactNode } from 'react';
import { useLang } from '../lib/i18n';
import { toUnits } from '../lib/money';

export type BadgeTone = 'success' | 'warning' | 'error' | 'info' | 'neutral';

export interface BadgeProps {
  tone: BadgeTone;
  title?: string;
  className?: string;
  /** Makes it a button, for a badge that opens what it is about. */
  onClick?: () => void;
  children: ReactNode;
}

/** C-BADGE (components/05, UI-ACC-040). */
export function Badge({ tone, title, className, onClick, children }: BadgeProps) {
  const cls = `ui-badge ui-badge--${tone}${className ? ` ${className}` : ''}`;
  return onClick
    ? <button type="button" className={cls} title={title} onClick={onClick}>{children}</button>
    : <span className={cls} title={title}>{children}</span>;
}

/** Invoice / bill status: open, partly settled, settled, void. */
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

/** Receipt / payment: how much of it is allocated to documents. */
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
