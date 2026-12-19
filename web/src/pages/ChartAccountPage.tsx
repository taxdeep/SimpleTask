import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createChartAccount,
  deactivateChartAccount,
  listChartAccounts,
  updateChartAccount,
} from '../lib/api';
import { useLang } from '../lib/i18n';
import { rank } from '../lib/search';
import { currencyOptions, normCurrency } from '../lib/currencies';
import Combobox from '../components/Combobox';
import ListFilter, { useListFilter } from '../components/ListFilter';
import type { ChartAccount, ChartInput } from '../lib/types';

const emptyForm: ChartInput = {
  code: '', name: '', type: 'asset', currency: 'CAD', is_postable: true,
};

const typeLabel: Record<ChartInput['type'], string> = {
  asset: 'asset', liability: 'liability', equity: 'equity',
  income: 'income', expense: 'expense',
};

/**
 * Chart of Accounts page: list every GL account with its current-year balance,
 * and create / edit / deactivate accounts. Deactivate is a soft delete, so
 * historical journal lines stay intact.
 */
export default function ChartAccountPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [accounts, setAccounts] = useState<ChartAccount[]>([]);
  const [form, setForm] = useState<ChartInput>(emptyForm);
  const [editingCode, setEditingCode] = useState('');
  const [q, setQ, listRef] = useListFilter<HTMLElement>();
  const shownAccounts = useMemo(() => rank(accounts, q, (a) => [a.code, a.name, a.type, a.currency, a.control_module]), [accounts, q]);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  async function refresh() {
    try {
      const list = await listChartAccounts(companyID);
      setAccounts(list ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : '加载失败');
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  function resetForm() {
    setForm({ ...emptyForm, currency: 'CAD' });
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
      setError(err instanceof Error ? err.message : '操作失败');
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

  async function handleDeactivate(a: ChartAccount) {
    if (!window.confirm(`${t('chart.deactivate')}? ${a.code} ${a.name}`)) return;
    setError('');
    try {
      await deactivateChartAccount(companyID, a.code);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : '停用失败');
    }
  }

  const set = (k: keyof ChartInput) =>
    (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
      setForm((f) => ({ ...f, [k]: e.target.value }));

  const net = (a: ChartAccount) =>
    (parseFloat(a.debit || '0') - parseFloat(a.credit || '0')).toFixed(2);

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
                <select value={form.type} onChange={set('type')}>
                  {(Object.keys(typeLabel) as ChartInput['type'][]).map((ty) => (
                    <option key={ty} value={ty}>{t(`chart.type.${ty}`)}</option>
                  ))}
                </select>
              </label>
            </div>
            <div className="form-row">
              <label>
                {t('chart.currency')}
                <Combobox value={form.currency} onChange={(x) => setForm((f) => ({ ...f, currency: normCurrency(x) }))} options={currencyOptions} freeText className="w-60" />
              </label>
              <label className="chk">
                <input
                  type="checkbox"
                  checked={form.is_postable}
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
                <th className="num">{t('chart.net')}</th>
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
                  <td>{a.name}</td>
                  <td>{t(`chart.type.${a.type}`)}</td>
                  <td>{a.currency}</td>
                  <td>{a.is_postable ? t('common.yes') : t('common.no')}</td>
                  <td>{a.control_module || '—'}</td>
                  <td className="num">{net(a)}</td>
                  <td>
                    {a.is_active && (
                      <>
                        <button className="ghost" onClick={() => handleEdit(a)}>{t('chart.edit')}</button>
                        <button className="ghost danger" onClick={() => handleDeactivate(a)}>{t('chart.deactivate')}</button>
                      </>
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
