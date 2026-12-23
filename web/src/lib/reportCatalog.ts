import type { TKey } from './i18n';

/**
 * The report catalogue shown on the reports home: every report Citus can
 * produce, by section, as a link (path under /c/{companyID}) with the
 * settings that make it that report. Titles and descriptions are i18n keys
 * rpt.<id> / rpt.<id>.desc.
 */
export type ReportSection = 'overview' | 'accounting' | 'receivable' | 'payable' | 'tax' | 'banking' | 'payroll';

export interface ReportDef {
  id: string;
  section: ReportSection;
  to: string;
  /** Payroll is admin-only on the server. */
  admin?: boolean;
  /** Extra search words (both languages). */
  keywords?: string;
}

export const SECTIONS: ReportSection[] = ['overview', 'accounting', 'receivable', 'payable', 'tax', 'banking', 'payroll'];

export const REPORTS: ReportDef[] = [
  { id: 'pl', section: 'overview', to: '/reports?tab=income', keywords: 'profit loss income statement 损益 利润' },
  { id: 'pl_month', section: 'overview', to: '/reports?tab=income&by=month', keywords: 'profit loss by month 月度' },
  { id: 'pl_quarter', section: 'overview', to: '/reports?tab=income&period=this_year&by=quarter', keywords: 'quarterly 季度' },
  { id: 'pl_12m', section: 'overview', to: '/reports?tab=income&period=last_12_months&by=month', keywords: 'trend 趋势 12 months' },
  { id: 'pl_cmp_year', section: 'overview', to: '/reports?tab=income&cmp=prev_year,prev_year.amt,prev_year.pct', keywords: 'comparison year 对比 同比' },
  { id: 'pl_cmp_period', section: 'overview', to: '/reports?tab=income&period=last_month&cmp=prev_period,prev_period.amt,prev_period.pct', keywords: 'comparison month 对比 环比' },
  { id: 'bs', section: 'overview', to: '/reports?tab=balance', keywords: 'balance sheet 资产 负债' },
  { id: 'bs_cmp', section: 'overview', to: '/reports?tab=balance&cmp=prev_year,prev_year.amt,prev_year.pct', keywords: 'balance sheet comparison 对比' },
  { id: 'bs_month', section: 'overview', to: '/reports?tab=balance&by=month', keywords: 'balance sheet month 月末' },
  { id: 'tb', section: 'accounting', to: '/reports?tab=trial', keywords: 'trial balance 试算' },
  { id: 'ledger', section: 'accounting', to: '/reports?tab=detail', keywords: 'general ledger account transactions 明细 总账' },
  { id: 'journal', section: 'accounting', to: '/entries', keywords: 'journal entries 凭证' },
  { id: 'coa', section: 'accounting', to: '/chart', keywords: 'chart of accounts 科目' },
  { id: 'num_check', section: 'accounting', to: '/numbering/check', keywords: 'numbering gaps missing void duplicate invoice audit 编号 缺号 断号 作废 重复' },
  { id: 'ar_aging', section: 'receivable', to: '/reports?tab=ar_aging', keywords: 'accounts receivable aging 应收 账龄' },
  { id: 'ar_open', section: 'receivable', to: '/ar?status=open', keywords: 'open invoices unpaid 发票 未收' },
  { id: 'ap_aging', section: 'payable', to: '/reports?tab=ap_aging', keywords: 'accounts payable aging 应付 账龄' },
  { id: 'ap_open', section: 'payable', to: '/ap?status=open', keywords: 'unpaid bills 账单 未付' },
  { id: 'tax_returns', section: 'tax', to: '/tax?tab=returns', keywords: 'gst hst sales tax return 销售税 申报' },
  { id: 'recon', section: 'banking', to: '/reconcile', keywords: 'reconciliation 对账' },
  { id: 'bank_register', section: 'banking', to: '/bank', keywords: 'bank register 银行 流水' },
  { id: 'payroll_runs', section: 'payroll', to: '/payroll', admin: true, keywords: 'payroll pay runs 工资' },
];

export const sectionKey = (s: ReportSection) => `rpt.section.${s}` as TKey;
export const titleKey = (id: string) => `rpt.${id}` as TKey;
export const descKey = (id: string) => `rpt.${id}.desc` as TKey;

/** Favourites and recently opened reports, per company, in localStorage. */
const favKey = (cid: string) => `citus.reports.fav.${cid}`;
const recentKey = (cid: string) => `citus.reports.recent.${cid}`;
const DEFAULT_FAV = ['pl', 'bs', 'tb'];

function readList(key: string, fallback: string[]): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? 'null');
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : fallback;
  } catch {
    return fallback;
  }
}

export const readFavourites = (cid: string) => readList(favKey(cid), DEFAULT_FAV);
export const writeFavourites = (cid: string, ids: string[]) => localStorage.setItem(favKey(cid), JSON.stringify(ids));
export const readRecent = (cid: string) => readList(recentKey(cid), []);

/** Remember a report as opened (most recent first, at most 6). */
export function noteOpened(cid: string, id: string) {
  const list = [id, ...readRecent(cid).filter((x) => x !== id)].slice(0, 6);
  localStorage.setItem(recentKey(cid), JSON.stringify(list));
}
