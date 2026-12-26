import { useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { Ban, RotateCcw } from 'lucide-react';
import { createParty, deleteParty, isConflict, listTaxCodes, updateParty, type TaxCode } from '../../lib/api';
import { postableOptions, useChartAccounts } from '../../lib/accounts';
import { useCompanyCurrencies } from '../../lib/currencies';
import type { Mod } from '../../lib/docs';
import { useLang } from '../../lib/i18n';
import { differs, newTab, useLeaveGuard } from '../../lib/leaveGuard';
import { plainUnits, toUnits } from '../../lib/money';
import { allReady, useNeeded } from '../../lib/needed';
import { activateParty, getParty, PARTY_KIND } from '../../lib/parties';
import { taxOptions } from '../../lib/partyLabel';
import type { Party, PartyInput } from '../../lib/types';
import { Button, Checkbox, Combobox, confirm, Field, FormGrid, Input, MoneyInput, Panel, Select, toast } from '../../ui';
import ActionError from '../ActionError';
import EditConflict from '../EditConflict';
import LoadProblem from '../LoadProblem';

/** The fields as they are typed. */
function toForm(p?: Party) {
  return {
    name: p?.name ?? '',
    contact: p?.contact_name ?? '',
    currency: p?.currency ?? '',
    taxNo: p?.tax_reg_no ?? '',
    both: p?.type === 'both',
    email: p?.email ?? '',
    phone: p?.phone ?? '',
    address: p?.address ?? '',
    shipping: p?.shipping_address ?? '',
    terms: p?.payment_terms_days == null ? '' : String(p.payment_terms_days),
    limit: p?.credit_limit == null ? '' : plainUnits(toUnits(p.credit_limit)),
    account: p?.default_account ?? '',
    tax: p?.default_tax_code ?? '',
    notes: p?.notes ?? '',
  };
}
type Form = ReturnType<typeof toForm>;
type Problems = Partial<Record<keyof Form, string>>;

/**
 * The profile of a customer or vendor, new or being edited. An edit starts
 * from `party`; a newer one is taken over only while nothing was typed.
 */
export default function PartyForm({ companyID, mod, party, balance = '', readOnly = false, onSaved, onCancel }: {
  companyID: string;
  mod: Mod;
  party?: Party;
  /** What is still open, said before deactivating; '' for nothing. */
  balance?: string;
  readOnly?: boolean;
  onSaved: (p: Party) => void;
  /** Leaves the form of a new party; an edit goes back to what was saved. */
  onCancel?: () => void;
}) {
  const { t } = useLang();
  const kind = PARTY_KIND[mod];
  const sells = mod === 'ar';
  const chart = useChartAccounts(companyID);
  const cur = useCompanyCurrencies(companyID);
  const taxes = useNeeded(async () => (await listTaxCodes(companyID)) ?? [], [] as TaxCode[], [companyID]);
  const needs = [chart, cur, taxes];

  /** What the edit started from. */
  const [from, setFrom] = useState(party);
  const [form, setForm] = useState<Form>(() => toForm(party));
  const [problems, setProblems] = useState<Problems>({});
  const [error, setError] = useState('');
  const [conflict, setConflict] = useState(false);
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLFormElement>(null);
  const dirty = !readOnly && differs(form, toForm(from));
  const release = useLeaveGuard(dirty, newTab);

  function start(p?: Party) {
    setFrom(p);
    setForm(toForm(p));
    setProblems({});
    setError('');
    setConflict(false);
  }
  useEffect(() => {
    if (party && party.version !== from?.version && !dirty) start(party);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [party]);

  const currency = form.currency || cur.base;
  const set = <K extends keyof Form>(k: K) => (v: Form[K]) => {
    setForm((f) => ({ ...f, [k]: v }));
    setProblems((p) => ({ ...p, [k]: undefined }));
  };
  const accountOpts = useMemo(() => {
    const list = postableOptions(chart.accounts, { types: sells ? ['income'] : ['expense', 'asset'], bank: false });
    // A contact on both sides may have the other side's account.
    const own = chart.accounts.find((a) => a.code === form.account);
    return own && !list.some((o) => o.value === own.code) ? [...list, { value: own.code, label: `${own.code} · ${own.name}` }] : list;
  }, [chart.accounts, sells, form.account]);
  const taxOpts = useMemo(() => taxOptions(taxes.data), [taxes.data]);

  function check(): Problems {
    const p: Problems = {};
    if (!form.name.trim()) p.name = t('party.err.name');
    if (form.email.trim() && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(form.email.trim())) p.email = t('party.err.email');
    if (form.terms && Number(form.terms) > 365) p.terms = t('party.err.terms');
    return p;
  }

  async function save(e?: FormEvent) {
    e?.preventDefault();
    if (busy || readOnly || !allReady(needs)) return;
    const p = check();
    setProblems(p);
    setError('');
    // An amount that is not one marks its own box.
    if (Object.keys(p).length || box.current?.querySelector('.ui-moneyinput[aria-invalid="true"]')) {
      requestAnimationFrame(() => box.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus());
      return;
    }
    const input: PartyInput = {
      type: form.both ? 'both' : kind,
      name: form.name.trim(), contact_name: form.contact.trim(), email: form.email.trim(), phone: form.phone.trim(),
      address: form.address.trim(), tax_reg_no: form.taxNo.trim(), currency, notes: form.notes.trim(),
      payment_terms_days: form.terms === '' ? null : Number(form.terms),
      default_account: form.account, default_tax_code: form.tax,
      ...(sells ? { shipping_address: form.shipping.trim(), credit_limit: form.limit || null } : {}),
      version: from?.version,
    };
    setBusy(true);
    try {
      const saved = from ? await updateParty(companyID, from.id, input) : await createParty(companyID, input);
      toast.success(from ? t('common.saved') : t('common.added').replace('{name}', () => saved.name));
      if (from) start(saved);
      else release();
      onSaved(saved);
    } catch (err) {
      if (isConflict(err)) setConflict(true);
      else setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }
  const saveRef = useRef(save);
  saveRef.current = save;

  // Leave the field first, so what was typed in it counts.
  function onKey(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || (e.key !== 'Enter' && e.key.toLowerCase() !== 's')) return;
    e.preventDefault();
    e.stopPropagation();
    (document.activeElement as HTMLElement | null)?.blur();
    setTimeout(() => saveRef.current(), 0);
  }

  async function takeTheirs() {
    try {
      const p = await getParty(companyID, from!.id);
      start(p);
      onSaved(p);
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.loadFailed'));
    }
  }

  async function toggleActive() {
    if (!from || busy) return;
    const off = from.is_active;
    if (off && !(await confirm({
      title: t('party.offAsk').replace('{name}', () => from.name),
      body: [balance && t('party.offOwing').replace('{amt}', balance), t('party.offBody')].filter(Boolean).join('\n'),
      confirmLabel: t('party.delete'), danger: true,
    }))) return;
    setBusy(true);
    setError('');
    try {
      if (off) await deleteParty(companyID, from.id);
      const p = off ? await getParty(companyID, from.id) : await activateParty(companyID, from.id);
      toast.success(t(off ? 'party.offDone' : 'party.onDone').replace('{name}', () => p.name));
      start(p);
      onSaved(p);
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  const codes = !currency || cur.codes.includes(currency) ? cur.codes : [...cur.codes, currency];
  const at = { layout: 'left' } as const;
  return (
    <form ref={box} className="pty-form" onSubmit={save} onKeyDownCapture={onKey} noValidate data-create={party ? undefined : 'party'}>
      {conflict && <EditConflict onLoad={takeTheirs} />}
      <fieldset disabled={readOnly}>
        <Panel title={t('party.panel.basic')} padding="default">
          <FormGrid>
            <Field {...at} label={t('party.name')} required width="fill" error={problems.name}>
              <Input value={form.name} onChange={set('name')} maxLength={120} placeholder={t('party.namePh')} />
            </Field>
            <Field {...at} label={t('party.contact')} width="lg">
              <Input value={form.contact} onChange={set('contact')} maxLength={80} />
            </Field>
            <Field {...at} label={t('party.phone')} width="lg">
              <Input value={form.phone} onChange={set('phone')} maxLength={40} />
            </Field>
            <Field {...at} label={t('party.email')} width="xl" error={problems.email}>
              <Input value={form.email} onChange={set('email')} type="email" maxLength={120} />
            </Field>
            <Field {...at} label={t('party.taxNo')} width="lg">
              <Input value={form.taxNo} onChange={set('taxNo')} maxLength={40} />
            </Field>
            <div className="pty-check">
              <Checkbox checked={form.both} onChange={set('both')} label={t(sells ? 'party.alsoVendor' : 'party.alsoCustomer')} />
            </div>
          </FormGrid>
        </Panel>
        <Panel title={t('party.panel.address')} padding="default">
          <FormGrid>
            <Field {...at} label={t(sells ? 'party.billing' : 'party.address')} width="fill">
              <Input value={form.address} onChange={set('address')} rows={3} maxLength={300} />
            </Field>
            {sells && (
              <Field {...at} label={t('party.shipping')} width="fill">
                <Input value={form.shipping} onChange={set('shipping')} rows={3} maxLength={300} />
              </Field>
            )}
          </FormGrid>
        </Panel>
        <Panel title={t('party.panel.defaults')} padding="default">
          <FormGrid>
            <Field {...at} label={t('party.currency')} width="sm">
              <Select value={currency} onChange={set('currency')} options={codes.map((c) => ({ value: c, label: c }))} />
            </Field>
            <Field {...at} label={t('party.termsDays')} width="sm" error={problems.terms} hint={t('party.termsHint')}>
              <Input value={form.terms} onChange={set('terms')} type="int" maxLength={3} />
            </Field>
            {sells && (
              <Field {...at} label={`${t('party.limit')} (${currency})`} width="md" hint={t('party.limitHint')}>
                <MoneyInput value={form.limit} onChange={set('limit')} />
              </Field>
            )}
            <Field {...at} label={t(sells ? 'party.account.ar' : 'party.account.ap')} width="xl" hint={t('party.accountHint')}>
              <Combobox value={form.account} onChange={set('account')} options={accountOpts} emptyLabel={t('party.noAccount')} placeholder={t('party.noAccount')} />
            </Field>
            <Field {...at} label={t('party.defaultTax')} width="xl">
              <Combobox value={form.tax} onChange={set('tax')} options={taxOpts} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
            </Field>
          </FormGrid>
        </Panel>
        <Panel title={t('party.notes')} padding="default">
          <Input value={form.notes} onChange={set('notes')} rows={3} maxLength={500} ariaLabel={t('party.notes')} />
        </Panel>
      </fieldset>
      <LoadProblem of={needs} />
      <ActionError text={error} />
      {!readOnly && (
        <div className="entry-actions pty-actions">
          {from && (from.is_active
            ? <button type="button" className="ghost danger" disabled={busy || dirty} title={dirty ? t('party.saveFirst') : undefined} onClick={toggleActive}><Ban size={14} aria-hidden /> {t('party.delete')}</button>
            : <button type="button" className="ghost" disabled={busy || dirty} title={dirty ? t('party.saveFirst') : undefined} onClick={toggleActive}><RotateCcw size={14} aria-hidden /> {t('party.activate')}</button>)}
          <span className="grow" />
          {(!from || dirty) && <Button variant="secondary" disabled={busy} onClick={() => (from ? start(from) : onCancel?.())}>{t('common.cancel')}</Button>}
          <Button type="submit" variant="primary" loading={busy} disabled={!allReady(needs)}>{t('common.save')}</Button>
        </div>
      )}
    </form>
  );
}
