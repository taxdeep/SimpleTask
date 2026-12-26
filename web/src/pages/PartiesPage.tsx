import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createParty,
  deleteParty,
  listParties,
  listTaxCodes,
  updateParty,
} from '../lib/api';
import { useLatest } from '../lib/latest';
import { useLang } from '../lib/i18n';
import { useCreateIntent } from '../lib/createIntent';
import { rank } from '../lib/search';
import { useCompanyCurrencies } from '../lib/currencies';
import Combobox from '../components/Combobox';
import ListFilter, { useListFilter } from '../components/ListFilter';
import type { Party, PartyInput } from '../lib/types';
import type { TaxCode } from '../lib/api';
import { taxOptions } from '../lib/partyLabel';
import { confirm } from '../ui';

type Kind = 'customer' | 'vendor';

const emptyForm: PartyInput = {
  type: 'customer', name: '', email: '', phone: '', address: '',
  tax_reg_no: '', currency: 'CAD', notes: '', default_tax_code: '',
};

export default function PartiesPage({ kind }: { kind: Kind }) {
  const { companyID = '' } = useParams();
  const cur = useCompanyCurrencies(companyID);
  const { t } = useLang();
  const [parties, setParties] = useState<Party[]>([]);
  const [form, setForm] = useState<PartyInput>(emptyForm);
  const [editingId, setEditingId] = useState('');
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(loadFailed);
  }, [companyID]);
  const [q, setQ, listRef] = useListFilter<HTMLElement>();
  const shownParties = useMemo(() => rank(parties, q, (p) => [p.name, p.email, p.phone, p.tax_reg_no, p.address, p.notes]), [parties, q]);
  const [error, setError] = useState('');
  // A failed load shows in the page's error area instead of an empty list (A-22).
  const loadFailed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  // A new contact defaults to the base currency once the company is known.
  useEffect(() => {
    if (cur.loaded && !editingId) setForm((f) => ({ ...f, currency: cur.base }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cur.loaded, cur.base]);

  const latest = useLatest();
  async function refresh() {
    const live = latest();
    try {
      const list = await listParties(companyID, kind);
      if (live()) setParties(list ?? []);
    } catch (e) {
      if (live()) setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, kind]);

  function resetForm() {
    setForm({ ...emptyForm, type: kind, currency: cur.base });
    setEditingId('');
  }

  // "＋ New › Add customer / supplier": a blank form.
  useCreateIntent(['party'], () => resetForm());

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setOk('');
    setBusy(true);
    try {
      const payload: PartyInput = { ...form, type: kind };
      if (editingId) {
        await updateParty(companyID, editingId, payload);
        setOk(t('common.save') + ' ✓');
      } else {
        await createParty(companyID, payload);
        setOk(t('party.add') + ' ✓');
      }
      resetForm();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleEdit(p: Party) {
    setError('');
    setEditingId(p.id);
    setForm({
      type: p.type, name: p.name, email: p.email, phone: p.phone,
      address: p.address, tax_reg_no: p.tax_reg_no, currency: p.currency,
      notes: p.notes, default_tax_code: p.default_tax_code ?? '',
    });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  async function handleDelete(p: Party) {
    if (!(await confirm({ title: `${t('party.delete')}?`, body: p.name, confirmLabel: t('party.delete'), danger: true }))) return;
    setError('');
    try {
      await deleteParty(companyID, p.id);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('parties.deleteFailed'));
    }
  }

  const set = (k: keyof PartyInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setForm((f) => ({ ...f, [k]: e.target.value }));

  return (
    <div className="page">
      <main className="content">
        <div className="list-head">
          <h2>{kind === 'customer' ? t('nav.customers') : t('nav.vendors')}</h2>
          <span className="muted">{parties.length}</span>
        </div>

        <section className="card" data-create="party">
          <h3>{editingId ? t('party.edit') : t('party.add')}</h3>
          <form onSubmit={handleSubmit} className="party-form">
            <div className="form-row">
              <label className="grow">
                {t('party.name')}
                <input value={form.name} onChange={set('name')} required placeholder={t('party.namePh')} />
              </label>
              <label>
                {t('party.currency')}
                <select value={form.currency} onChange={(e) => setForm((f) => ({ ...f, currency: e.target.value }))} className="w-60">
                  {(cur.codes.includes(form.currency) ? cur.codes : [...cur.codes, form.currency]).map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </label>
            </div>
            <div className="form-row">
              <label className="grow">
                {t('party.email')}
                <input type="email" value={form.email} onChange={set('email')} />
              </label>
              <label className="grow">
                {t('party.phone')}
                <input value={form.phone} onChange={set('phone')} />
              </label>
            </div>
            <div className="form-row">
              <label className="grow">
                {t('party.taxNo')}
                <input value={form.tax_reg_no} onChange={set('tax_reg_no')} />
              </label>
              <label>
                {t('party.defaultTax')}
                <Combobox value={form.default_tax_code ?? ''} onChange={(v) => setForm((f) => ({ ...f, default_tax_code: v }))} options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} noMatchText={t('search.noMatch')} />
              </label>
              <label className="grow">
                {t('party.address')}
                <input value={form.address} onChange={set('address')} />
              </label>
            </div>
            <label>
              {t('party.notes')}
              <textarea value={form.notes} onChange={set('notes')} rows={2} />
            </label>
            <div className="form-row">
              <button className="primary" type="submit" disabled={busy}>
                {editingId ? t('common.save') : t('party.add')}
              </button>
              {editingId && (
                <button className="ghost" type="button" onClick={resetForm}>{t('common.cancel')}</button>
              )}
            </div>
          </form>
        </section>

        <section className="card list-card" ref={listRef}>
          <ListFilter value={q} onChange={setQ} shown={shownParties.length} total={parties.length} />
          <table className="report">
            <thead>
              <tr>
                <th>{t('party.name')}</th>
                <th>{t('party.type')}</th>
                <th>{t('party.email')}</th>
                <th>{t('party.phone')}</th>
                <th>{t('party.currency')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {shownParties.length === 0 && (
                <tr><td colSpan={6} className="muted">{t(q ? 'search.noMatch' : 'party.empty')}</td></tr>
              )}
              {shownParties.map((p) => (
                <tr key={p.id}>
                  <td>{p.name}</td>
                  <td>
                    {p.type === 'both' ? t('party.both')
                      : p.type === 'vendor' ? t('party.vendor')
                      : t('party.customer')}
                  </td>
                  <td>{p.email || '—'}</td>
                  <td>{p.phone || '—'}</td>
                  <td>{p.currency}</td>
                  <td>
                    <button className="ghost" onClick={() => handleEdit(p)}>{t('party.edit')}</button>
                    <button className="ghost danger" onClick={() => handleDelete(p)}>{t('party.delete')}</button>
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
