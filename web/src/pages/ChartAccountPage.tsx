import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createChartAccount,
  deactivateChartAccount,
  isConflict,
  listAccountRoles,
  listChartAccounts,
  reactivateChartAccount,
  setAccountRole,
  updateChartAccount,
} from '../lib/api';
import { fmtUnits, toUnits } from '../lib/money';
import { useLatest } from '../lib/latest';
import { useLang, type TKey } from '../lib/i18n';
import { differs, useLeaveGuard } from '../lib/leaveGuard';
import { rank } from '../lib/search';
import { useCompanyCurrencies } from '../lib/currencies';
import EditConflict from '../components/EditConflict';
import LoadProblem from '../components/LoadProblem';
import { useListFilter } from '../lib/useUrlText';
import { REPORT_GROUPS, type AccountRole, type ChartAccount, type ChartInput } from '../lib/types';
import { confirm, SearchBox, toast } from '../ui';
import { useCreateIntent } from '../lib/createIntent';
import { scrollBehavior } from '../lib/motion';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';

const emptyForm: ChartInput = {
  code: '', name: '', type: 'asset', currency: 'CAD', is_postable: true, report_group: '', parent_code: '',
};

/** Accounts in tree order: each top-level account followed by its sub-accounts. */
function treeOrder(list: ChartAccount[]): ChartAccount[] {
  const codes = new Set(list.map((a) => a.code));
  const kids = new Map<string, ChartAccount[]>();
  const top: ChartAccount[] = [];
  for (const a of list) {
    if (a.parent_code && codes.has(a.parent_code)) {
      kids.set(a.parent_code, [...(kids.get(a.parent_code) ?? []), a]);
    } else {
      top.push(a);
    }
  }
  return top.flatMap((a) => [a, ...(kids.get(a.code) ?? [])]);
}

/** The label key of a system role; an unknown role shows as itself. */
const ROLE_KEYS = new Set<string>(['ar_control', 'ap_control', 'current_earnings', 'retained_earnings',
  'opening_equity', 'fx_gain_loss', 'fx_unrealized', 'default_cash', 'undeposited_funds', 'sales_tax', 'purchase_tax']);

const typeLabel: Record<ChartInput['type'], string> = {
  asset: 'asset', liability: 'liability', equity: 'equity',
  income: 'income', expense: 'expense',
};

/**
 * Chart of Accounts page: every GL account with its balance (cumulative for
 * balance-sheet accounts, the current fiscal year for income and expense),
 * create / edit / deactivate / reactivate, and the system accounts (which
 * account receives the opening balances, exchange differences, tax, …).
 * Deactivate is a soft delete, so historical journal lines stay intact.
 * System and control accounts keep their type, currency and postable flag
 * and cannot be deactivated; the server enforces the same.
 */
export default function ChartAccountPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const cur = useCompanyCurrencies(companyID);
  const [accounts, setAccounts] = useState<ChartAccount[]>([]);
  const [roles, setRoles] = useState<AccountRole[]>([]);
  const roleLabel = (r: string) => (ROLE_KEYS.has(r) ? t(`role.${r}` as TKey) : r);
  const [form, setForm] = useState<ChartInput>(emptyForm);
  /** The form as it was opened. */
  const [clean, setClean] = useState<ChartInput>(emptyForm);
  useLeaveGuard(differs(form, clean));
  const [editingCode, setEditingCode] = useState('');
  const [filter, listRef] = useListFilter<HTMLElement>();
  const q = filter.text;
  const shownAccounts = useMemo(
    () => (q ? rank(accounts, q, (a) => [a.code, a.name, a.type, a.currency, a.control_module]) : treeOrder(accounts)),
    [accounts, q],
  );
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  /** Somebody else saved the account being edited. */
  const [conflict, setConflict] = useState(false);

  const latest = useLatest();
  async function refresh(): Promise<ChartAccount[] | undefined> {
    const live = latest();
    try {
      const [list, rl] = await Promise.all([listChartAccounts(companyID), listAccountRoles(companyID)]);
      if (!live()) return;
      setAccounts(list ?? []);
      setRoles(rl ?? []);
      return list ?? [];
    } catch (e) {
      if (live()) setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  function start(code: string, f: ChartInput) {
    setConflict(false);
    setEditingCode(code);
    setForm(f);
    setClean(f);
  }
  const resetForm = () => start('', { ...emptyForm, currency: cur.base });

  // "＋ New › Add account": a blank form.
  useCreateIntent(['account'], () => resetForm());

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      if (editingCode) {
        await updateChartAccount(companyID, editingCode, form);
        toast.success(t('common.saved'));
      } else {
        await createChartAccount(companyID, form);
        toast.success(t('common.added').replace('{name}', () => `${form.code} · ${form.name}`));
      }
      resetForm();
      await refresh();
    } catch (err) {
      await refresh(); // it may have been saved
      if (isConflict(err)) setConflict(true);
      else setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function loadLatest() {
    const a = (await refresh())?.find((x) => x.code === editingCode);
    if (a) handleEdit(a);
  }

  function handleEdit(a: ChartAccount) {
    setError('');
    start(a.code, {
      code: a.code, name: a.name, type: a.type,
      currency: a.currency, is_postable: a.is_postable,
      report_group: a.report_group, parent_code: a.parent_code, version: a.version,
    });
    window.scrollTo({ top: 0, behavior: scrollBehavior() });
  }

  async function handleReactivate(a: ChartAccount) {
    setError('');
    try {
      await reactivateChartAccount(companyID, a.code);
      toast.success(`${t('chart.reactivate')} · ${a.code}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  async function handleRole(r: AccountRole, code: string) {
    if (!code || code === r.code) return;
    if (!(await confirm({
      title: roleLabel(r.role), confirmLabel: t('common.save'),
      body: t('chart.roleConfirm').replace('{role}', roleLabel(r.role)).replace('{from}', r.code).replace('{to}', code),
    }))) return;
    setError('');
    try {
      await setAccountRole(companyID, r.role, code);
      toast.success(`${roleLabel(r.role)} → ${code}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  async function handleDeactivate(a: ChartAccount) {
    if (!(await confirm({ title: `${t('chart.deactivate')}?`, body: `${a.code} ${a.name}`, confirmLabel: t('chart.deactivate'), danger: true }))) return;
    setError('');
    try {
      await deactivateChartAccount(companyID, a.code);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  // A new account defaults to the base currency once the company is known.
  useEffect(() => {
    if (!cur.ready || editingCode) return;
    setForm((f) => ({ ...f, currency: cur.base }));
    setClean((f) => ({ ...f, currency: cur.base }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cur.ready, cur.base]);

  // Only asset and liability accounts may be kept in a foreign currency (the
  // server enforces the same rule); income, expense and equity use the base.
  const foreignOk = form.type === 'asset' || form.type === 'liability';
  const currencyCodes = foreignOk
    ? (cur.codes.includes(form.currency) ? cur.codes : [...cur.codes, form.currency])
    : [cur.base];

  function setType(ty: ChartInput['type']) {
    // A new type has its own groups (the server infers one) and parents.
    setForm((f) => ({
      ...f, type: ty, currency: ty === 'asset' || ty === 'liability' ? f.currency : cur.base,
      report_group: '', parent_code: '',
    }));
  }

  const set = (k: keyof ChartInput) =>
    (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
      setForm((f) => ({ ...f, [k]: e.target.value }));

  // A system or control account: only its name may change.
  const locked = (a?: ChartAccount) => !!a && (!!a.control_module || (a.roles?.length ?? 0) > 0);
  const editingAccount = editingCode ? accounts.find((a) => a.code === editingCode) : undefined;
  const fieldsLocked = locked(editingAccount);

  // Sub-accounts are one level deep: a parent is an active top-level account
  // of the same type; an account with sub-accounts cannot have a parent.
  const hasChildren = !!editingCode && accounts.some((a) => a.parent_code === editingCode);
  const parentChoices = accounts.filter((a) => a.type === form.type && !a.parent_code
    && a.code !== editingCode && (a.is_active || a.code === form.parent_code));
  const parent = form.parent_code ? accounts.find((a) => a.code === form.parent_code) : undefined;
  const groupShown = parent ? parent.report_group : form.report_group;

  // Accounts that may hold a role: active, postable, not a control account,
  // of the role's type and in the base currency (the server's rule).
  const roleChoices = (r: AccountRole) => {
    const list = accounts.filter((a) => a.is_active && a.is_postable
      && (!a.control_module || (r.role === 'default_cash' && a.control_module === 'bank'))
      && a.type === r.type && a.currency === cur.base);
    return list.some((a) => a.code === r.code) || !r.code ? list : [{ code: r.code, name: r.name } as ChartAccount, ...list];
  };

  return (
    <div className="page">
      <main className="content">
        <div className="list-head">
          <h2>{t('chart.title')}</h2>
          <span className="muted">{accounts.length}</span>
        </div>
        <LoadProblem of={[cur]} />
        <ActionError text={error} />

        <section className="card" data-create="account">
          <h3>{editingCode ? `${t('chart.edit')} · ${editingCode}` : t('chart.add')}</h3>
          {conflict && <EditConflict onLoad={loadLatest} />}
          <form onSubmit={handleSubmit} className="party-form">
            <div className="form-row">
              <label>
                {t('chart.code')}
                <input
                  value={form.code}
                  onChange={set('code')}
                  required
                  disabled={!!editingCode}
                  placeholder="1100"
                  className="w-90"
                />
              </label>
              <label className="grow">
                {t('chart.name')}
                <input value={form.name} onChange={set('name')} required placeholder={t('chart.namePh')} />
              </label>
              <label>
                {t('chart.type')}
                <select value={form.type} onChange={(e) => setType(e.target.value as ChartInput['type'])} disabled={fieldsLocked}>
                  {(Object.keys(typeLabel) as ChartInput['type'][]).map((ty) => (
                    <option key={ty} value={ty}>{t(`chart.type.${ty}`)}</option>
                  ))}
                </select>
              </label>
            </div>
            <div className="form-row">
              <label>
                {t('chart.currency')}
                <select
                  value={foreignOk ? form.currency : cur.base}
                  onChange={(e) => setForm((f) => ({ ...f, currency: e.target.value }))}
                  disabled={!foreignOk || fieldsLocked}
                  className="w-90"
                >
                  {currencyCodes.map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </label>
              <span className="muted small chart-cur-hint">
                {fieldsLocked
                  ? t('chart.lockedHint')
                  : !foreignOk
                  ? t('chart.currencyBaseOnly')
                  : cur.codes.length <= 1
                    ? t('chart.currencyEnableHint')
                    : ''}
              </span>
              <label className="chk">
                <input
                  type="checkbox"
                  checked={form.is_postable}
                  disabled={fieldsLocked}
                  onChange={(e) => setForm((f) => ({ ...f, is_postable: e.target.checked }))}
                />
                {t('chart.postable')}
              </label>
              <div className="grow" />
            </div>
            <div className="form-row">
              <label>
                {t('chart.parent')}
                <select
                  value={form.parent_code ?? ''}
                  onChange={(e) => setForm((f) => ({ ...f, parent_code: e.target.value }))}
                  disabled={hasChildren}
                  title={hasChildren ? t('chart.hasChildren') : t('chart.parentHint')}
                >
                  <option value="">{t('chart.parentNone')}</option>
                  {parentChoices.map((a) => (
                    <option key={a.code} value={a.code}>{a.code} · {a.name}</option>
                  ))}
                </select>
              </label>
              <label>
                {t('chart.group')}
                <select
                  value={groupShown ?? ''}
                  onChange={(e) => setForm((f) => ({ ...f, report_group: e.target.value as ChartInput['report_group'] }))}
                  disabled={!!parent}
                  title={parent ? t('chart.parentHint') : undefined}
                >
                  {!groupShown && <option value="">—</option>}
                  {REPORT_GROUPS[form.type].map((g) => (
                    <option key={g} value={g}>{t(`group.${g}` as TKey)}</option>
                  ))}
                </select>
              </label>
              <span className="muted small chart-cur-hint">{hasChildren ? t('chart.hasChildren') : t('chart.parentHint')}</span>
              <div className="grow" />
            </div>
            <div className="form-row">
              <button className="primary" type="submit" disabled={busy || !cur.ready}>
                {editingCode ? t('common.save') : t('chart.add')}
              </button>
              {editingCode && (
                <button className="ghost" type="button" onClick={resetForm}>{t('common.cancel')}</button>
              )}
            </div>
          </form>
        </section>

        <section className="card list-card" ref={listRef}>
          <SearchBox box={filter} shown={shownAccounts.length} total={accounts.length} placeholder={t('search.filter')} />
          <table className="report">
            <thead>
              <tr>
                <th>{t('chart.code')}</th>
                <th>{t('chart.name')}</th>
                <th>{t('chart.type')}</th>
                <th>{t('chart.group')}</th>
                <th>{t('chart.currency')}</th>
                <th>{t('chart.postable')}</th>
                <th>{t('chart.control')}</th>
                <th className="num" title={t('chart.balanceHint')}>{t('chart.balance')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {shownAccounts.length === 0 && (
                <EmptyRow cols={9} onClear={q ? () => filter.set('') : undefined} title={t('chart.empty')}
                  action={{ label: t('chart.add'), onClick: () => document.querySelector<HTMLElement>('[data-create="account"] input')?.focus() }} />
              )}
              {shownAccounts.map((a) => (
                <tr key={a.id} className={`${a.is_active ? '' : 'muted'}${a.parent_code && !q ? ' chart-sub' : ''}`}>
                  <td>{a.code}</td>
                  <td>
                    {a.name}
                    {(a.roles ?? []).map((r) => <span key={r} className="chart-role">{roleLabel(r)}</span>)}
                  </td>
                  <td>{t(`chart.type.${a.type}`)}</td>
                  <td>{a.report_group ? t(`group.${a.report_group}` as TKey) : '—'}</td>
                  <td>{a.currency}</td>
                  <td>{a.is_postable ? t('common.yes') : t('common.no')}</td>
                  <td>{a.control_module || '—'}</td>
                  <td className="num">{fmtUnits(toUnits(a.balance))}</td>
                  <td className="nowrap">
                    {a.is_active ? (
                      <>
                        <button className="ghost" onClick={() => handleEdit(a)}>{t('chart.edit')}</button>
                        {!locked(a) && (
                          <button className="ghost danger" onClick={() => handleDeactivate(a)}>{t('chart.deactivate')}</button>
                        )}
                      </>
                    ) : (
                      <button className="ghost" onClick={() => handleReactivate(a)}>{t('chart.reactivate')}</button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>

        <section className="card">
          <h3>{t('chart.systemTitle')}</h3>
          <p className="muted small">{t('chart.systemHint')}</p>
          <table className="report">
            <thead>
              <tr>
                <th>{t('chart.role')}</th>
                <th>{t('chart.type')}</th>
                <th>{t('chart.roleAccount')}</th>
              </tr>
            </thead>
            <tbody>
              {roles.map((r) => (
                <tr key={r.role}>
                  <td>{roleLabel(r.role)}</td>
                  <td>{t(`chart.type.${r.type}`)}</td>
                  <td>
                    {r.editable ? (
                      <select value={r.code} onChange={(e) => handleRole(r, e.target.value)}>
                        {roleChoices(r).map((a) => (
                          <option key={a.code} value={a.code}>{a.code} · {a.name || t('chart.roleMissing')}</option>
                        ))}
                      </select>
                    ) : (
                      <span>
                        {r.code} · {r.name || t('chart.roleMissing')}{' '}
                        <span className="muted small">({t('chart.roleFixed')})</span>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>

      </main>
    </div>
  );
}
