import { FormEvent, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createParty,
  deleteParty,
  isConflict,
  listParties,
  listTaxCodes,
  updateParty,
} from '../lib/api';
import { useLatest } from '../lib/latest';
import { useLang } from '../lib/i18n';
import { differs, useLeaveGuard } from '../lib/leaveGuard';
import { allReady, useNeeded } from '../lib/needed';
import { useCreateIntent } from '../lib/createIntent';
import { rank } from '../lib/search';
import { useCompanyCurrencies } from '../lib/currencies';
import EditConflict from '../components/EditConflict';
import LoadProblem from '../components/LoadProblem';
import { useListFilter } from '../lib/useUrlText';
import type { Party, PartyInput } from '../lib/types';
import type { TaxCode } from '../lib/api';
import { taxOptions } from '../lib/partyLabel';
import { Combobox, confirm, SearchBox, toast } from '../ui';
import { scrollBehavior } from '../lib/motion';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';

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
  /** The form as it was opened. */
  const [clean, setClean] = useState<PartyInput>(emptyForm);
  useLeaveGuard(differs(form, clean));
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);
  const taxOpts = useMemo(() => taxOptions(taxes.data), [taxes.data]);
  const needs = [cur, taxes];
  const [filter, listRef] = useListFilter<HTMLElement>();
  const q = filter.text;
  const shownParties = useMemo(() => rank(parties, q, (p) => [p.name, p.email, p.phone, p.tax_reg_no, p.address, p.notes]), [parties, q]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  /** Somebody else saved the contact being edited. */
  const [conflict, setConflict] = useState(false);

  // A new contact defaults to the base currency once the company is known.
  useEffect(() => {
    if (!cur.ready || editingId) return;
    setForm((f) => ({ ...f, currency: cur.base }));
    setClean((f) => ({ ...f, currency: cur.base }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cur.ready, cur.base]);

  const latest = useLatest();
  async function refresh(): Promise<Party[] | undefined> {
    const live = latest();
    try {
      const list = (await listParties(companyID, kind)) ?? [];
      if (live()) setParties(list);
      return list;
    } catch (e) {
      if (live()) setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    resetForm();
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, kind]);

  function start(id: string, f: PartyInput) {
    setConflict(false);
    setEditingId(id);
    setForm(f);
    setClean(f);
  }
  const resetForm = () => start('', { ...emptyForm, type: kind, currency: cur.base });

  // "＋ New › Add customer / supplier": a blank form.
  useCreateIntent(['party'], () => resetForm());

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      if (editingId) {
        await updateParty(companyID, editingId, form);
        toast.success(t('common.saved'));
      } else {
        await createParty(companyID, form);
        toast.success(t('common.added').replace('{name}', () => form.name));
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
    const p = (await refresh())?.find((x) => x.id === editingId);
    if (p) handleEdit(p);
    else resetForm(); // deleted, or no longer of this kind
  }

  function handleEdit(p: Party) {
    setError('');
    start(p.id, {
      type: p.type, name: p.name, email: p.email, phone: p.phone,
      address: p.address, tax_reg_no: p.tax_reg_no, currency: p.currency,
      notes: p.notes, default_tax_code: p.default_tax_code ?? '', version: p.version,
    });
    window.scrollTo({ top: 0, behavior: scrollBehavior() });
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
        <LoadProblem of={needs} />
        <ActionError text={error} />

        <section className="card" data-create="party">
          <h3>{editingId ? t('party.edit') : t('party.add')}</h3>
          {conflict && <EditConflict onLoad={loadLatest} />}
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
                <Combobox value={form.default_tax_code ?? ''} onChange={(v) => setForm((f) => ({ ...f, default_tax_code: v }))} options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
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
              <label className="check">
                <input type="checkbox" checked={form.type === 'both'} onChange={(e) => setForm((f) => ({ ...f, type: e.target.checked ? 'both' : kind }))} />
                {t(kind === 'customer' ? 'party.alsoVendor' : 'party.alsoCustomer')}
              </label>
            </div>
            <div className="form-row">
              <button className="primary" type="submit" disabled={busy || !allReady(needs)}>
                {editingId ? t('common.save') : t('party.add')}
              </button>
              {editingId && (
                <button className="ghost" type="button" onClick={resetForm}>{t('common.cancel')}</button>
              )}
            </div>
          </form>
        </section>

        <section className="card list-card" ref={listRef}>
          <SearchBox box={filter} shown={shownParties.length} total={parties.length} placeholder={t('search.filter')} />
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
                <EmptyRow cols={6} loading={!allReady(needs)} onClear={q ? () => filter.set('') : undefined} title={t('party.empty')}
                  action={{ label: t('party.add'), onClick: () => document.querySelector<HTMLElement>('[data-create="party"] input')?.focus() }} />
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

      </main>
    </div>
  );
}
