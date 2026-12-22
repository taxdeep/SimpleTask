import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createChartAccount,
  deactivateChartAccount,
  listAccountRoles,
  listChartAccounts,
  reactivateChartAccount,
  setAccountRole,
  updateChartAccount,
} from '../lib/api';
import { fmtUnits, toUnits } from '../lib/money';
import { useLang, type TKey } from '../lib/i18n';
import { rank } from '../lib/search';
import { useCompanyCurrencies } from '../lib/currencies';
import ListFilter, { useListFilter } from '../components/ListFilter';
import type { AccountRole, ChartAccount, ChartInput } from '../lib/types';
import { confirm } from '../ui';

const emptyForm: ChartInput = {
  code: '', name: '', type: 'asset', currency: 'CAD', is_postable: true,
};

/** The label key of a system role; an unknown role shows as itself. */
const ROLE_KEYS = new Set<string>(['ar_control', 'ap_control', 'current_earnings', 'retained_earnings',
  'opening_equity', 'fx_gain_loss', 'default_cash', 'undeposited_funds', 'sales_tax', 'purchase_tax']);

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
  const [editingCode, setEditingCode] = useState('');
  const [q, setQ, listRef] = useListFilter<HTMLElement>();
  const shownAccounts = useMemo(() => rank(accounts, q, (a) => [a.code, a.name, a.type, a.currency, a.control_module]), [accounts, q]);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  async function refresh() {
    try {
      const [list, rl] = await Promise.all([listChartAccounts(companyID), listAccountRoles(companyID)]);
      setAccounts(list ?? []);
      setRoles(rl ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  function resetForm() {
    setForm({ ...emptyForm, currency: cur.base });
    setEditingCode('');
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setOk('');
    setBusy(true);
    try {
      if (editingCode) {
        await updateChartAccount(companyID, editingCode, form);
        setOk(t('common.save') + ' ✓');
      } else {
        await createChartAccount(companyID, form);
        setOk(t('chart.add') + ' ✓');
      }
      resetForm();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function handleEdit(a: ChartAccount) {
    setError('');
    setEditingCode(a.code);
    setForm({
      code: a.code, name: a.name, type: a.type,
      currency: a.currency, is_postable: a.is_postable,
    });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  async function handleReactivate(a: ChartAccount) {
    setError('');
    setOk('');
    try {
      await reactivateChartAccount(companyID, a.code);
      setOk(`${t('chart.reactivate')} ✓ ${a.code}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  async function handleRole(r: AccountRole, code: string) {
    if (!code || code === r.code) return;
    setError('');
    setOk('');
    try {
      await setAccountRole(companyID, r.role, code);
      setOk(`${roleLabel(r.role)} → ${code} ✓`);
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
    if (cur.loaded && !editingCode) setForm((f) => ({ ...f, currency: cur.base }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cur.loaded, cur.base]);

  // Only asset and liability accounts may be kept in a foreign currency (the
  // server enforces the same rule); income, expense and equity use the base.
  const foreignOk = form.type === 'asset' || form.type === 'liability';
  const currencyCodes = foreignOk
    ? (cur.codes.includes(form.currency) ? cur.codes : [...cur.codes, form.currency])
    : [cur.base];

  function setType(ty: ChartInput['type']) {
    setForm((f) => ({ ...f, type: ty, currency: ty === 'asset' || ty === 'liability' ? f.currency : cur.base }));
  }

  const set = (k: keyof ChartInput) =>
    (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
      setForm((f) => ({ ...f, [k]: e.target.value }));

  // A system or control account: only its name may change.
  const locked = (a?: ChartAccount) => !!a && (!!a.control_module || (a.roles?.length ?? 0) > 0);
  const editingAccount = editingCode ? accounts.find((a) => a.code === editingCode) : undefined;
  const fieldsLocked = locked(editingAccount);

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

        <section className="card">
          <h3>{editingCode ? `${t('chart.edit')} · ${editingCode}` : t('chart.add')}</h3>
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
              <button className="primary" type="submit" disabled={busy}>
                {editingCode ? t('common.save') : t('chart.add')}
              </button>
              {editingCode && (
                <button className="ghost" type="button" onClick={resetForm}>{t('common.cancel')}</button>
              )}
            </div>
          </form>
        </section>

        <section className="card list-card" ref={listRef}>
          <ListFilter value={q} onChange={setQ} shown={shownAccounts.length} total={accounts.length} />
          <table className="report">
            <thead>
              <tr>
                <th>{t('chart.code')}</th>
                <th>{t('chart.name')}</th>
                <th>{t('chart.type')}</th>
                <th>{t('chart.currency')}</th>
                <th>{t('chart.postable')}</th>
                <th>{t('chart.control')}</th>
                <th className="num" title={t('chart.balanceHint')}>{t('chart.balance')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {shownAccounts.length === 0 && (
                <tr><td colSpan={8} className="muted">{t(q ? 'search.noMatch' : 'chart.empty')}</td></tr>
              )}
              {shownAccounts.map((a) => (
                <tr key={a.id} className={a.is_active ? '' : 'muted'}>
                  <td>{a.code}</td>
                  <td>
                    {a.name}
                    {(a.roles ?? []).map((r) => <span key={r} className="chart-role">{roleLabel(r)}</span>)}
                  </td>
                  <td>{t(`chart.type.${a.type}`)}</td>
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

        <div className="admin-msgs">
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </div>
      </main>
    </div>
  );
}
