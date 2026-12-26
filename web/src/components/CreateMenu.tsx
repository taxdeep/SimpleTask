import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Plus } from 'lucide-react';
import { listBankAccounts } from '../lib/api';
import { useLang, type TKey } from '../lib/i18n';
import type { BankAccount } from '../lib/types';
import { getItem } from '../lib/storage';

/** Storage key of the bank account last opened on the bank page. */
export const lastBankKey = (companyID: string) => `citus.bank.last.${companyID}`;

type Item = { key: TKey; to: string };
type Column = { key: TKey; items: Item[] };

/**
 * CreateMenu — the "＋ New" button above the menu (QuickBooks' Create): a panel of
 * everything that can be created, in four columns. Each item opens its page
 * with ?new=<form>, which scrolls to and focuses that form (lib/createIntent).
 * Alt+N opens it; arrow keys move, Enter opens, Esc closes.
 */
export default function CreateMenu({ companyID, role }: { companyID: string; role: string }) {
  const { t } = useLang();
  const location = useLocation();
  const [open, setOpen] = useState(false);
  const [banks, setBanks] = useState<BankAccount[] | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  const admin = ['owner', 'admin', 'sysadmin'].includes(role);
  const base = `/c/${companyID}`;

  // Bank accounts, for the banking column's links (fetched on each open so
  // a new account shows up).
  useEffect(() => {
    if (!open) return;
    listBankAccounts(companyID)
      .then((l) => setBanks(l ?? []))
      .catch(() => setBanks([]));
  }, [open, companyID]);

  // Close on navigation and on a click outside.
  useEffect(() => setOpen(false), [location.pathname, location.search]);
  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', away);
    return () => document.removeEventListener('mousedown', away);
  }, [open]);

  // Alt+N anywhere.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.altKey && !e.ctrlKey && !e.metaKey && (e.key === 'n' || e.key === 'N' || e.code === 'KeyN')) {
        e.preventDefault();
        setOpen((o) => !o);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // Focus the first item when the panel opens.
  useEffect(() => {
    if (open) box.current?.querySelector<HTMLElement>('.create-item')?.focus();
  }, [open, banks]);

  // Banking: the account last used on the bank page, else the first active
  // one; deposits go to a bank account, card payments to a card.
  const active = (banks ?? []).filter((b) => b.is_active);
  const last = getItem(lastBankKey(companyID)) ?? '';
  const prefer = (list: BankAccount[]) => list.find((b) => b.id === last) ?? list[0];
  const anyAcc = prefer(active);
  const bankAcc = prefer(active.filter((b) => b.kind !== 'credit_card'));
  const card = prefer(active.filter((b) => b.kind === 'credit_card'));
  const q = (id: string) => encodeURIComponent(id);

  const banking: Item[] = [];
  if (anyAcc) {
    if (bankAcc) banking.push({ key: 'create.cheque', to: `${base}/cheques/new?account=${q(bankAcc.gl_code)}&new=cheque` });
    banking.push({ key: 'create.bankTx', to: `${base}/bank?account=${q(anyAcc.id)}&new=bank_tx` });
    if (bankAcc) banking.push({ key: 'create.deposit', to: `${base}/bank?account=${q(bankAcc.id)}&new=deposit` });
    if (active.length > 1) banking.push({ key: 'create.transfer', to: `${base}/bank/transfer` });
    if (card) banking.push({ key: 'create.cardPay', to: `${base}/bank/transfer?to=${q(card.id)}` });
    banking.push({ key: 'create.reconcile', to: `${base}/reconcile?account=${q(anyAcc.id)}` });
    banking.push({ key: 'create.intake', to: `${base}/intake` });
  } else {
    // Nothing can be entered before the first account; later ones are added on the bank page.
    banking.push({ key: 'create.bankAccount', to: `${base}/bank?new=bank_account` });
  }

  const columns: Column[] = [
    { key: 'create.group.sales', items: [
      { key: 'create.invoice', to: `${base}/ar/invoices/new?new=invoice` },
      { key: 'create.receipt', to: `${base}/ar/receipts/new?new=receipt` },
      { key: 'create.credit', to: `${base}/ar/credits/new?new=credit` },
      { key: 'create.customer', to: `${base}/customers?new=party` },
    ] },
    { key: 'create.group.purchases', items: [
      { key: 'create.bill', to: `${base}/ap/bills/new?new=bill` },
      { key: 'create.payment', to: `${base}/ap/payments/new?new=payment` },
      { key: 'create.vcredit', to: `${base}/ap/credits/new?new=credit` },
      { key: 'create.vendor', to: `${base}/vendors?new=party` },
    ] },
    { key: 'create.group.bank', items: banks ? banking : [] },
    { key: 'create.group.other', items: [
      { key: 'create.journal', to: `${base}/entries/new` },
      ...(admin ? [
        { key: 'create.account' as TKey, to: `${base}/chart?new=account` },
        { key: 'create.payRun' as TKey, to: `${base}/payroll?tab=runs&new=pay_run` },
        { key: 'create.employee' as TKey, to: `${base}/payroll?tab=employees&new=employee` },
      ] : []),
    ] },
  ];

  /** Arrow keys: up / down within a column, left / right across columns. */
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key === 'Escape') {
      setOpen(false);
      button.current?.focus();
      return;
    }
    const cur = document.activeElement as HTMLElement | null;
    const col = Number(cur?.dataset.col ?? -1);
    const row = Number(cur?.dataset.row ?? -1);
    if (col < 0) return;
    const at = (c: number, r: number) =>
      box.current?.querySelector<HTMLElement>(`.create-item[data-col="${c}"][data-row="${r}"]`);
    const rows = (c: number) => columns[c]?.items.length ?? 0;
    let target: HTMLElement | null | undefined;
    if (e.key === 'ArrowDown') target = at(col, (row + 1) % rows(col));
    else if (e.key === 'ArrowUp') target = at(col, (row - 1 + rows(col)) % rows(col));
    else if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      const step = e.key === 'ArrowRight' ? 1 : -1;
      for (let c = col + step; c >= 0 && c < columns.length; c += step) {
        if (rows(c) > 0) {
          target = at(c, Math.min(row, rows(c) - 1));
          break;
        }
      }
    }
    if (target) {
      e.preventDefault();
      target.focus();
    }
  }

  return (
    <div className="create-menu" ref={box} onKeyDown={onKeyDown}>
      <button
        ref={button}
        type="button"
        className={`create-button${open ? ' open' : ''}`}
        aria-haspopup="true"
        aria-expanded={open}
        title={`${t('create.button')} (Alt+N)`}
        onClick={() => setOpen((o) => !o)}
      >
        <Plus size={16} strokeWidth={2.25} aria-hidden />
        <span>{t('create.button')}</span>
      </button>
      {open && (
        <div className="create-panel" role="menu">
          {columns.map((c, ci) => (
            <div key={c.key} className="create-col">
              <div className="create-col-head">{t(c.key)}</div>
              {c.items.length === 0 && <div className="muted small">{t('common.loading')}</div>}
              {c.items.map((it, ri) => (
                <Link
                  key={it.key}
                  to={it.to}
                  role="menuitem"
                  className="create-item"
                  data-col={ci}
                  data-row={ri}
                  onClick={() => setOpen(false)}
                >
                  {t(it.key)}
                </Link>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
