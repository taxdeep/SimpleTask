import { KeyboardEvent, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  listAPBills,
  listAPCredits,
  listAPPayments,
  listARCredits,
  listARInvoices,
  listARReceipts,
  listBankAccounts,
  listChartAccounts,
  listJournal,
  listParties,
  myCompanies,
  type JournalEntry,
} from '../lib/api';
import type {
  BankAccount,
  BillListItem,
  ChartAccount,
  Company,
  InvoiceListItem,
  Party,
  PaymentListItem,
  ReceiptListItem,
} from '../lib/types';
import { useLang, type TKey } from '../lib/i18n';
import { entryNo, entrySource } from '../lib/journal';
import { amountQuery, matchScore, queryAmount } from '../lib/search';
import Highlight from './Highlight';
import { fmtUnits, toUnits } from '../lib/money';

/** A page the search can jump to (the shell's nav items). */
export interface SearchPage {
  to: string;
  /** i18n key of the page title; also picks its extra keywords. */
  key: string;
  icon: string;
}

type Group = 'pages' | 'accounts' | 'parties' | 'invoices' | 'bills' | 'receipts' | 'payments' | 'credits' | 'vendorCredits' | 'entries' | 'bank' | 'companies';

interface Hit {
  group: Group;
  id: string;
  title: string;
  subtitle?: string;
  to: string;
  icon?: string;
  /** Searched fields; the first is the primary one (ranked higher). */
  fields: (string | undefined)[];
  /** Matched as a number. */
  amount?: string;
}

/** Everything searchable in one company. Fetched once and cached briefly. */
interface CompanyData {
  accounts: ChartAccount[];
  parties: Party[];
  invoices: InvoiceListItem[];
  receipts: ReceiptListItem[];
  bills: BillListItem[];
  payments: PaymentListItem[];
  credits: Awaited<ReturnType<typeof listARCredits>>;
  vendorCredits: Awaited<ReturnType<typeof listAPCredits>>;
  banks: BankAccount[];
}

// Refetched on focus once older than this, so a just-posted invoice shows up.
const TTL_MS = 15_000;
const PER_GROUP = 5;
const GROUP_ORDER: Group[] = ['pages', 'invoices', 'bills', 'parties', 'accounts', 'receipts', 'payments', 'credits', 'vendorCredits', 'entries', 'bank', 'companies'];

// Module-level cache: the shell remounts on every route change, so caching
// here keeps typing instant after the first load.
const companyCache = new Map<string, { at: number; data: Promise<CompanyData> }>();
let companiesCache: { at: number; data: Promise<Company[]> } | null = null;

/** Settle a list request to [] on error, so one failing module (e.g. no
 *  permission) never blanks the whole search. */
function soft<T>(p: Promise<T[] | null | undefined>): Promise<T[]> {
  return p.then((x) => x ?? []).catch(() => []);
}

function loadCompany(cid: string): Promise<CompanyData> {
  const hit = companyCache.get(cid);
  if (hit && Date.now() - hit.at < TTL_MS) return hit.data;
  const data = Promise.all([
    soft(listChartAccounts(cid)),
    soft(listParties(cid, 'all')),
    soft(listARInvoices(cid)),
    soft(listARReceipts(cid)),
    soft(listAPBills(cid)),
    soft(listAPPayments(cid)),
    soft(listARCredits(cid)),
    soft(listAPCredits(cid)),
    soft(listBankAccounts(cid)),
  ]).then(([accounts, parties, invoices, receipts, bills, payments, credits, vendorCredits, banks]) => ({
    accounts, parties, invoices, receipts, bills, payments, credits, vendorCredits, banks,
  }));
  companyCache.set(cid, { at: Date.now(), data });
  return data;
}

/**
 * Entries that are no document of their own list — cheques, other bank
 * transactions, manual entries — of an amount, or with a line of it.
 */
async function entriesOf(cid: string, amount: string): Promise<JournalEntry[]> {
  const pages = await Promise.all(['bank', 'manual'].map((source) =>
    soft(listJournal(cid, { q: amount, source, limit: 20 }).then((p) => p.items))));
  const u = toUnits(amount);
  return pages.flat()
    .filter((e) => e.entry_type !== 'reversal' && !e.reversed_by_id)
    .sort((a, b) => Number(toUnits(b.total) === u) - Number(toUnits(a.total) === u) || b.entry_date.localeCompare(a.entry_date));
}

function loadCompanies(): Promise<Company[]> {
  if (companiesCache && Date.now() - companiesCache.at < TTL_MS) return companiesCache.data;
  const data = myCompanies().then((r) => r.companies ?? []).catch(() => [] as Company[]);
  companiesCache = { at: Date.now(), data };
  return data;
}

/** Extra words per page so e.g. "invoice" or "发票" finds AR in either language. */
const PAGE_KEYWORDS: Record<string, string> = {
  'nav.home': 'home dashboard 首页 仪表盘 概览',
  'nav.entries': 'journal entry voucher 凭证 分录 记账 日记账',
  'nav.ar': 'ar receivable invoice receipt sales 应收 发票 收款 销售',
  'nav.transfer': 'bank transfer move money between accounts 转账 银行转账 账户间转账',
  'nav.ap': 'ap payable bill payment purchase 应付 账单 付款 采购',
  'nav.customers': 'customer client 客户',
  'nav.vendors': 'vendor supplier 供应商',
  'nav.bank': 'bank cash deposit 银行 存款 现金',
  'nav.bankAccounts': 'bank accounts register deposit 银行账户 明细 存款汇总',
  'nav.reconcile': 'reconcile bank statement 对账 银行对账 核对',
  'nav.cheques': 'cheque check number register spoiled void write print 支票 开支票 打印支票 支票号 支票登记 作废支票',
  'nav.chart': 'chart of accounts coa 科目 科目表 会计科目',
  'nav.reports': 'reports trial balance sheet income statement profit loss 报表 试算平衡 资产负债表 利润表',
  'nav.periods': 'periods close year-end month-end 期间 月结 年结 结账',
  'nav.numbering': 'numbering number sequence prefix invoice number 编号 单据号 前缀 流水号',
  'nav.members': 'members users roles 成员 用户 权限',
  'nav.admin': 'admin settings 系统管理 设置',
  'nav.companies': 'companies books switch 账套 公司 切换',
};

const GROUP_LABEL: Record<Group, TKey> = {
  pages: 'search.g.pages',
  accounts: 'search.g.accounts',
  parties: 'search.g.parties',
  invoices: 'search.g.invoices',
  bills: 'search.g.bills',
  receipts: 'search.g.receipts',
  payments: 'search.g.payments',
  credits: 'ar.tab.credits',
  vendorCredits: 'ap.tab.credits',
  entries: 'search.g.entries',
  bank: 'search.g.bank',
  companies: 'search.g.companies',
};

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

/**
 * GlobalSearch — the toolbar search box. Finds pages, accounts, customers /
 * vendors, invoices, bills, receipts, payments, credits, bank accounts and
 * companies — and by amount also cheques, bank transactions and journal entries —
 * and jumps to the matching screen (pre-filtered via `?q=` where the target is
 * a list).
 *
 * Shortcuts: Ctrl/⌘+K or "/" focuses it from anywhere; ↑/↓ move; Enter opens;
 * Esc closes.
 *
 * Data is loaded on focus (not on page load) from the existing list
 * endpoints and matched client-side; it is cached for a few seconds and the
 * previous results stay visible while a refresh is in flight.
 */
export default function GlobalSearch({ companyID, pages }: { companyID?: string; pages: SearchPage[] }) {
  const { t } = useLang();
  const navigate = useNavigate();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listRef = useRef<HTMLDivElement | null>(null);
  const listId = useId();
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [data, setData] = useState<CompanyData | null>(null);
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(false);

  // Global shortcut: Ctrl/⌘+K anywhere; "/" when not typing in a field.
  useEffect(() => {
    function onKey(e: globalThis.KeyboardEvent) {
      const el = e.target as HTMLElement | null;
      const typing = !!el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);
      if ((e.key === 'k' || e.key === 'K') && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
      } else if (e.key === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey) {
        e.preventDefault();
        inputRef.current?.focus();
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // Drop the previous company's results when switching books.
  useEffect(() => {
    setData(null);
  }, [companyID]);

  function load() {
    setLoading(true);
    const jobs: Promise<unknown>[] = [loadCompanies().then(setCompanies)];
    if (companyID) jobs.push(loadCompany(companyID).then(setData));
    Promise.all(jobs).finally(() => setLoading(false));
  }

  // Entries are too many to load up front: an amount is looked up as typed.
  const amount = queryAmount(query);
  const [entries, setEntries] = useState<{ amount: string; items: JournalEntry[] } | null>(null);
  const looking = !!companyID && amount !== '' && entries?.amount !== amount;
  useEffect(() => {
    if (!companyID || !amount) {
      setEntries(null);
      return;
    }
    let live = true;
    const h = setTimeout(() => {
      entriesOf(companyID, amount).then((items) => live && setEntries({ amount, items }));
    }, 250);
    return () => {
      live = false;
      clearTimeout(h);
    };
  }, [companyID, amount]);

  const hits = useMemo<Hit[]>(() => {
    const out: Hit[] = [];
    const voided = (status: string) => (status === 'void' ? t('status.void') : '');
    // As the document lists word it.
    const docStatus = (status: string) =>
      status === 'posted' || status === 'partial' || status === 'paid' ? t(`status.doc.${status}`) : voided(status);
    for (const p of pages) {
      const label = t(p.key as TKey);
      out.push({ group: 'pages', id: p.to, title: label, to: p.to, icon: p.icon, fields: [label, PAGE_KEYWORDS[p.key]] });
    }
    const cid = companyID;
    if (cid && data) {
      for (const a of data.accounts) {
        out.push({
          group: 'accounts', id: a.id,
          title: `${a.code} · ${a.name}`,
          subtitle: [t(`chart.type.${a.type}` as TKey), a.currency, a.is_active ? '' : t('search.inactive')].filter(Boolean).join(' · '),
          to: `/c/${cid}/reports?account=${encodeURIComponent(a.code)}`,
          fields: [a.code, a.name, a.type],
        });
      }
      for (const p of data.parties) {
        const page = p.type === 'vendor' ? 'vendors' : 'customers';
        const kind = p.type === 'both' ? t('party.both') : p.type === 'vendor' ? t('party.vendor') : t('party.customer');
        out.push({
          group: 'parties', id: p.id,
          title: p.name,
          subtitle: [kind, p.email, p.phone].filter(Boolean).join(' · '),
          to: `/c/${cid}/${page}?q=${encodeURIComponent(p.name)}`,
          fields: [p.name, p.email, p.phone, p.tax_reg_no, p.notes],
        });
      }
      for (const i of data.invoices) {
        out.push({
          group: 'invoices', id: i.id,
          title: i.invoice_no,
          subtitle: [i.contact_name, i.issue_date, `${fmtUnits(toUnits(i.total))} ${i.currency}`, docStatus(i.status)].filter(Boolean).join(' · '),
          to: `/c/${cid}/ar/invoices/${i.id}`,
          fields: [i.invoice_no, i.contact_name, i.issue_date, i.currency, i.status, docStatus(i.status)],
          amount: i.total,
        });
      }
      for (const b of data.bills) {
        out.push({
          group: 'bills', id: b.id,
          title: b.bill_no,
          subtitle: [b.vendor_name, b.vendor_ref, b.bill_date, `${fmtUnits(toUnits(b.total))} ${b.currency}`, docStatus(b.status)].filter(Boolean).join(' · '),
          to: `/c/${cid}/ap/bills/${b.id}`,
          fields: [b.bill_no, b.vendor_ref, b.vendor_name, b.bill_date, b.currency, b.status, docStatus(b.status)],
          amount: b.total,
        });
      }
      for (const r of data.receipts) {
        out.push({
          group: 'receipts', id: r.id,
          title: r.payment_no,
          subtitle: [r.contact_name, r.payment_date, `${fmtUnits(toUnits(r.amount))} ${r.currency}`, voided(r.status)].filter(Boolean).join(' · '),
          to: `/c/${cid}/ar/receipts/${r.id}`,
          fields: [r.payment_no, r.contact_name, r.payment_date, r.currency],
          amount: r.amount,
        });
      }
      for (const p of data.payments) {
        out.push({
          group: 'payments', id: p.id,
          title: p.payment_no,
          subtitle: [p.vendor_name, p.payment_date, `${fmtUnits(toUnits(p.amount))} ${p.currency}`, voided(p.status)].filter(Boolean).join(' · '),
          to: `/c/${cid}/ap/payments/${p.id}`,
          fields: [p.payment_no, p.vendor_name, p.payment_date, p.currency],
          amount: p.amount,
        });
      }
      for (const [group, mod, list] of [
        ['credits', 'ar', data.credits.map((x) => ({ ...x, party: x.contact_name }))],
        ['vendorCredits', 'ap', data.vendorCredits.map((x) => ({ ...x, party: x.vendor_name }))],
      ] as const) {
        for (const x of list) {
          out.push({
            group, id: x.id,
            title: x.credit_no,
            subtitle: [x.party, x.issue_date, `${fmtUnits(toUnits(x.total))} ${x.currency}`, voided(x.status)].filter(Boolean).join(' · '),
            to: `/c/${cid}/${mod}/credits/${x.id}`,
            fields: [x.credit_no, x.party, x.issue_date, x.currency, voided(x.status)],
            amount: x.total,
          });
        }
      }
      for (const b of data.banks) {
        out.push({
          group: 'bank', id: b.id,
          title: b.name,
          subtitle: [b.account_number, `${b.kind === 'credit_card' ? fmtUnits(-toUnits(b.balance)) : fmtUnits(toUnits(b.balance))} ${b.currency}`].filter(Boolean).join(' · '),
          to: `/c/${cid}/bank?account=${encodeURIComponent(b.id)}`,
          fields: [b.name, b.account_number],
        });
      }
    }
    for (const c of companies) {
      if (c.ID === companyID) continue;
      out.push({
        group: 'companies', id: c.ID,
        title: c.Name,
        subtitle: c.BaseCurrency,
        to: `/c/${c.ID}`,
        icon: '📚',
        fields: [c.Name, c.BaseCurrency],
      });
    }
    return out;
  }, [pages, data, companies, companyID, t]);

  // Ranked, capped per group, in a fixed group order. An empty query shows
  // just the pages as a quick launcher.
  const groups = useMemo(() => {
    const q = query.trim();
    const byGroup = new Map<Group, { hit: Hit; s: number }[]>();
    for (const hit of hits) {
      if (!q && hit.group !== 'pages') continue;
      const s = matchScore(q, hit.fields, hit.amount);
      if (s <= 0) continue;
      const arr = byGroup.get(hit.group) ?? [];
      arr.push({ hit, s });
      byGroup.set(hit.group, arr);
    }
    // Already matched and ordered; a line's amount does not show in the total.
    if (companyID && entries && entries.items.length > 0 && entries.amount === queryAmount(q)) {
      byGroup.set('entries', entries.items.map((e, i) => ({
        s: entries.items.length - i,
        hit: {
          group: 'entries', id: e.id, title: entryNo(e), to: `/c/${companyID}/entries/${e.id}`, fields: [],
          subtitle: [entrySource(e, t), e.memo || e.line_memo, e.entry_date, fmtUnits(toUnits(e.total))].filter(Boolean).join(' · '),
        },
      })));
    }
    return GROUP_ORDER.filter((g) => byGroup.has(g)).map((g) => {
      const all = byGroup.get(g)!;
      if (q) all.sort((a, b) => b.s - a.s);
      return { group: g, total: all.length, hits: (q ? all.slice(0, PER_GROUP) : all).map((x) => x.hit) };
    });
  }, [hits, query, entries, companyID, t]);

  const flat = useMemo(() => groups.flatMap((g) => g.hits), [groups]);

  useEffect(() => setActive(0), [query]);

  useEffect(() => {
    if (!open) return;
    listRef.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active, open]);

  function go(hit: Hit) {
    setOpen(false);
    setQuery('');
    inputRef.current?.blur();
    navigate(hit.to);
  }

  function handleKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setOpen(true);
      setActive((a) => (flat.length ? (a + 1) % flat.length : 0));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive((a) => (flat.length ? (a - 1 + flat.length) % flat.length : 0));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (flat[active]) go(flat[active]);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      if (query) setQuery('');
      else {
        setOpen(false);
        inputRef.current?.blur();
      }
    }
  }

  let idx = -1;
  const q = query.trim();
  const marked = amountQuery(q);

  return (
    <div className="gsearch">
      <input
        ref={inputRef}
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={open && flat[active] ? `${listId}-${active}` : undefined}
        autoComplete="off"
        spellCheck={false}
        placeholder={t('top.search')}
        value={query}
        onFocus={() => {
          setOpen(true);
          load();
        }}
        onBlur={() => setOpen(false)}
        onChange={(e) => {
          setQuery(e.target.value);
          setOpen(true);
        }}
        onKeyDown={handleKey}
      />
      {!query && <kbd className="gsearch-kbd">{isMac ? '⌘K' : 'Ctrl K'}</kbd>}
      {open && (
        <div
          ref={listRef}
          id={listId}
          role="listbox"
          className="gsearch-panel"
          onMouseDown={(e) => e.preventDefault()}
        >
          {groups.length === 0 && (
            <div className="gsearch-empty">{loading || looking ? t('common.loading') : t('search.noResults')}</div>
          )}
          {groups.map((g) => (
            <div key={g.group} className="gsearch-group">
              <div className="gsearch-group-title">
                {t(GROUP_LABEL[g.group])}
                {g.total > g.hits.length && <span className="muted"> · {g.hits.length}/{g.total}</span>}
              </div>
              {g.hits.map((hit) => {
                idx += 1;
                const i = idx;
                return (
                  <div
                    key={`${hit.group}:${hit.id}`}
                    id={`${listId}-${i}`}
                    role="option"
                    aria-selected={i === active}
                    data-active={i === active}
                    className={`gsearch-item ${i === active ? 'active' : ''}`}
                    onMouseEnter={() => setActive(i)}
                    onClick={() => go(hit)}
                  >
                    {hit.icon && <span className="gsearch-icon">{hit.icon}</span>}
                    <span className="gsearch-title"><Highlight text={hit.title} query={marked} /></span>
                    {hit.subtitle && (
                      <span className="gsearch-sub"><Highlight text={hit.subtitle} query={marked} /></span>
                    )}
                  </div>
                );
              })}
            </div>
          ))}
          {loading && groups.length > 0 && <div className="gsearch-foot muted">{t('common.loading')}</div>}
          {!loading && q && companyID && (
            <div className="gsearch-foot muted">{t('search.hint')}</div>
          )}
        </div>
      )}
    </div>
  );
}
