import { Fragment, useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  createTaxCode, fileTaxReturn, isConflict, listTaxCodes, listTaxReturns, payTaxReturn,
  previewTaxReturn, RequestError, unfileTaxReturn, updateTaxCode,
} from '../lib/api';
import type { TaxCode, TaxCodeInput, TaxReturn, TaxReturnSpec } from '../lib/api';
import type { ChartAccount } from '../lib/types';
import { useCompanyCurrencies } from '../lib/currencies';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { differs, newTab, useLeaveGuard } from '../lib/leaveGuard';
import { useLang } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import { todayStr } from '../lib/fiscalYear';
import { fmtUnits, toUnits } from '../lib/money';
import { hasBadDate } from '../lib/validity';
import EditConflict from '../components/EditConflict';
import LoadProblem from '../components/LoadProblem';
import { Badge, Combobox, type ComboOption, confirm, DatePicker, MessageBar, toast } from '../ui';
import { useUrlTab } from '../lib/urlTab';
import ActionError from '../components/ActionError';

const FORMS = ['GST34', 'QST', 'PST'] as const;
const PST_PROVINCES = ['BC', 'SK', 'MB'];
const TYPES = ['GST', 'HST', 'PST', 'RST', 'QST'];

const fmt = (s: string | undefined) => fmtUnits(toUnits(s));

/** "0.09975" → "9.975%". */
function pct(rate: string | undefined): string {
  const n = Number(rate ?? '0') * 100;
  return `${Number.isFinite(n) ? +n.toFixed(4) : 0}%`;
}

/** YYYY-MM-DD of the day after d. */
function nextDay(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() + 1);
  return t.toISOString().slice(0, 10);
}

/** The last day of d's month. */
function monthEnd(d: string): string {
  const t = new Date(`${d.slice(0, 7)}-01T00:00:00Z`);
  t.setUTCMonth(t.getUTCMonth() + 1);
  t.setUTCDate(0);
  return t.toISOString().slice(0, 10);
}

/** The previous calendar month of today, the usual monthly filing period. */
function lastMonth(): [string, string] {
  const t = new Date(`${todayStr().slice(0, 7)}-01T00:00:00Z`);
  t.setUTCDate(0);
  const end = t.toISOString().slice(0, 10);
  return [`${end.slice(0, 7)}-01`, end];
}

/**
 * Sales tax: the returns (GST/HST GST34, Québec QST, provincial PST / RST),
 * filed from the ledger's tax lines and paid from a bank account, and the
 * tax code maintenance (single and group codes, accounts, effective dates).
 */
export default function TaxPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [tab, setTab] = useUrlTab<'returns' | 'codes'>(['returns', 'codes'], 'returns');
  const chart = useChartAccounts(companyID);
  const { accounts } = chart;

  return (
    <div className="page">
      <main className="content">
        <section className="card">
          <div className="list-head">
            <h2>{t('tax.title')}</h2>
          </div>
          <LoadProblem of={[chart]} />
          <div className="report-tabs">
            {(['returns', 'codes'] as const).map((id) => (
              <button key={id} className={`pill ${tab === id ? 'active' : ''}`} onClick={() => setTab(id)}>
                {t(id === 'returns' ? 'tax.tab.returns' : 'tax.tab.codes')}
              </button>
            ))}
          </div>
          {tab === 'returns' ? <Returns companyID={companyID} accounts={accounts} /> : <Codes companyID={companyID} accounts={accounts} />}
        </section>
      </main>
    </div>
  );
}

// ── Returns ───────────────────────────────────────────────────────────────────

function Returns({ companyID, accounts }: { companyID: string; accounts: ChartAccount[] }) {
  const cur = useCompanyCurrencies(companyID);
  const { t } = useLang();
  const [returns, setReturns] = useState<TaxReturn[]>([]);
  const [spec, setSpec] = useState<TaxReturnSpec>(() => {
    const [a, b] = lastMonth();
    return { form: 'GST34', jurisdiction: '', period_start: a, period_end: b };
  });
  const [preview, setPreview] = useState<TaxReturn | null>(null);
  const [showLines, setShowLines] = useState(false);
  const [payFor, setPayFor] = useState('');
  const [payDate, setPayDate] = useState(() => todayStr());
  const [payAccount, setPayAccount] = useState('1000');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  // Tax is paid in the base currency, from a cash or bank account kept in it.
  const bankOpts = useMemo<ComboOption[]>(() => postableOptions(accounts, { types: ['asset'], currency: cur.base, base: cur.base }), [accounts, cur.base]);

  async function reload() {
    try {
      setReturns((await listTaxReturns(companyID)) ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }
  useEffect(() => { reload(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [companyID]);

  // Once the filed returns are known, start at the period after the last one.
  const [started, setStarted] = useState(false);
  useEffect(() => {
    if (started || returns.length === 0) return;
    setStarted(true);
    pickForm(spec.form, spec.jurisdiction);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [returns]);

  // A filed return of the same form whose period overlaps the chosen one.
  const overlap = returns.find((r) => r.form === spec.form && (spec.form !== 'PST' || r.jurisdiction === spec.jurisdiction) &&
    r.period_start <= spec.period_end && r.period_end >= spec.period_start);

  // The next period of a form starts after its last filed return.
  function pickForm(form: string, jurisdiction = '') {
    const last = returns.find((r) => r.form === form && (form !== 'PST' || r.jurisdiction === jurisdiction));
    let [a, b] = lastMonth();
    if (last) {
      a = nextDay(last.period_end);
      b = monthEnd(a);
    }
    setSpec({ form, jurisdiction, period_start: a, period_end: b });
    setPreview(null);
  }

  async function run(fn: () => Promise<void>) {
    setError(''); setBusy(true);
    try {
      await fn();
    } catch (e) {
      await reload(); // it may have been done all the same
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  const doPreview = () => run(async () => {
    if (hasBadDate()) throw new Error(t('ui.date.invalid'));
    setPreview(await previewTaxReturn(companyID, spec));
  });

  const doFile = () => run(async () => {
    if (!preview) return;
    if (hasBadDate()) throw new Error(t('ui.date.invalid'));
    if (!(await confirm({
      title: t('tax.file'), body: t('tax.fileConfirm'), confirmLabel: t('tax.file'),
      facts: [
        [t('tax.period'), `${spec.period_start} – ${spec.period_end}`],
        [t('tax.output'), fmt(preview.output_tax)],
        ...(spec.form === 'PST' ? [] : [[t('tax.input'), fmt(preview.input_tax)] as [string, string]]),
        [t(toUnits(preview.net_tax) < 0n ? 'tax.refund' : 'tax.net'), fmt(preview.net_tax)],
      ],
    }))) return;
    let r: TaxReturn;
    try {
      r = await fileTaxReturn(companyID, { ...spec, expected: {
        sales: preview.sales, output_tax: preview.output_tax, input_tax: preview.input_tax, lines: preview.lines?.length ?? 0,
      } });
    } catch (e) {
      // Not the figures that were looked at: show the new ones.
      if (e instanceof RequestError && e.code === 'tax.changed') setPreview(await previewTaxReturn(companyID, spec));
      throw e;
    }
    setPreview(r);
    toast.success(t('tax.filed'));
    await reload();
  });

  const doUnfile = (r: TaxReturn) => run(async () => {
    if (!(await confirm({ title: t('tax.unfile'), body: t('tax.unfileConfirm'), confirmLabel: t('tax.unfile'), danger: true }))) return;
    await unfileTaxReturn(companyID, r.id!);
    toast.success(t('tax.unfiled'));
    await reload();
  });

  const doPay = (r: TaxReturn) => run(async () => {
    if (hasBadDate()) throw new Error(t('ui.date.invalid'));
    const net = toUnits(r.net_tax), refund = net < 0n;
    const acct = bankOpts.find((o) => o.value === payAccount)?.label ?? payAccount;
    if (!(await confirm({
      title: `${t(refund ? 'tax.recordRefund' : 'tax.pay')} · ${fmtUnits(refund ? -net : net)} ${cur.base}`,
      body: t(refund ? 'tax.refundAsk' : 'tax.payAsk').replace('{acct}', () => acct).replace('{date}', payDate), confirmLabel: t('tax.postPayment'),
    }))) return;
    await payTaxReturn(companyID, r.id!, { date: payDate, account_code: payAccount });
    setPayFor('');
    toast.success(t('tax.paidOk'));
    await reload();
  });

  const isGST = spec.form === 'GST34';
  return (
    <>
      <div className="form-row">
        <label>{t('tax.form')}
          <select value={spec.form} onChange={(e) => pickForm(e.target.value, e.target.value === 'PST' ? 'BC' : '')}>
            {FORMS.map((f) => <option key={f} value={f}>{t(`tax.form.${f}` as 'tax.form.GST34')}</option>)}
          </select>
        </label>
        {spec.form === 'PST' && (
          <label>{t('tax.province')}
            <select value={spec.jurisdiction} onChange={(e) => pickForm('PST', e.target.value)}>
              {PST_PROVINCES.map((p) => <option key={p} value={p}>{p}</option>)}
            </select>
          </label>
        )}
        <label>{t('tax.periodStart')}<DatePicker value={spec.period_start} onChange={(v) => { setSpec({ ...spec, period_start: v }); setPreview(null); }} ariaLabel={t('tax.periodStart')} /></label>
        <label>{t('tax.periodEnd')}<DatePicker value={spec.period_end} onChange={(v) => { setSpec({ ...spec, period_end: v }); setPreview(null); }} ariaLabel={t('tax.periodEnd')} /></label>
        <button onClick={doPreview} disabled={busy}>{t('tax.preview')}</button>
        <button className="primary" onClick={doFile} disabled={busy || !preview || preview.status !== 'preview' || !!overlap}>{t('tax.file')}</button>
      </div>
      <p className="muted small">{t('tax.returnHint')}</p>
      {overlap && <MessageBar tone="warning">{t('tax.overlapHint').replace('{p}', `${overlap.period_start} – ${overlap.period_end}`)}</MessageBar>}
      <ActionError text={error} />

      {preview && (
        <div className="tax-return">
          <table className="report tax-summary">
            <tbody>
              <tr><td>{isGST ? '101 · ' : ''}{t(spec.form === 'PST' ? 'tax.pstSales' : 'tax.sales')}</td><td className="num">{fmt(preview.sales)}</td></tr>
              <tr><td>{isGST ? '103 · ' : ''}{t('tax.output')}</td><td className="num">{fmt(preview.output_tax)}</td></tr>
              {spec.form !== 'PST' && <tr><td>{isGST ? '106 · ' : ''}{t('tax.input')}</td><td className="num">{fmt(preview.input_tax)}</td></tr>}
              <tr className="total"><td>{isGST ? '109 · ' : ''}{t(toUnits(preview.net_tax) < 0n ? 'tax.refund' : 'tax.net')}</td><td className="num"><b>{fmt(preview.net_tax)}</b></td></tr>
            </tbody>
          </table>
          {preview.prior_lines > 0 && <MessageBar tone="warning">{t('tax.priorLines').replace('{n}', String(preview.prior_lines))}</MessageBar>}
          {preview.codes.length > 0 && (
            <table className="report">
              <thead><tr><th>{t('doc.tax')}</th><th>{t('tax.name')}</th><th className="num">{t('tax.output')}</th><th className="num">{t('tax.input')}</th></tr></thead>
              <tbody>
                {preview.codes.map((c) => (
                  <tr key={c.code}><td>{c.code}</td><td>{c.name}</td><td className="num">{fmt(c.output)}</td><td className="num">{fmt(c.input)}</td></tr>
                ))}
              </tbody>
            </table>
          )}
          {(preview.lines?.length ?? 0) > 0 && (
            <button className="link" onClick={() => setShowLines(!showLines)}>
              {t(showLines ? 'tax.hideLines' : 'tax.showLines').replace('{n}', String(preview.lines!.length))}
            </button>
          )}
          {showLines && preview.lines && (
            <table className="report small">
              <thead><tr><th>{t('tax.entryDate')}</th><th>#</th><th>{t('tax.memo')}</th><th>{t('doc.tax')}</th><th>{t('tax.account')}</th><th className="num">{t('tax.output')}</th><th className="num">{t('tax.input')}</th></tr></thead>
              <tbody>
                {preview.lines.map((l) => (
                  <tr key={l.line_id} className={l.prior ? 'row-active' : ''}>
                    <td>{l.entry_date}{l.prior ? ` · ${t('tax.prior')}` : ''}</td><td className="nowrap">{entryNo(l)}</td><td>{l.memo || l.source}</td>
                    <td>{l.tax_code}</td><td>{l.account_code}</td><td className="num">{fmt(l.output)}</td><td className="num">{fmt(l.input)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      <h3 className="list-sub">{t('tax.filedList')}</h3>
      <table className="report">
        <thead>
          <tr><th>{t('tax.form')}</th><th>{t('tax.period')}</th><th>{t('doc.status')}</th><th className="num">{t('tax.output')}</th><th className="num">{t('tax.input')}</th><th className="num">{t('tax.net')}</th><th>{t('tax.payment')}</th><th /></tr>
        </thead>
        <tbody>
          {returns.length === 0 && <tr><td colSpan={8} className="muted">{t('tax.noReturns')}</td></tr>}
          {returns.map((r, i) => {
            const latest = returns.findIndex((x) => x.form === r.form && x.jurisdiction === r.jurisdiction) === i;
            return (
              <Fragment key={r.id}>
                <tr className={payFor === r.id ? 'row-active' : ''}>
                  <td>{r.form}{r.jurisdiction && r.form === 'PST' ? ` ${r.jurisdiction}` : ''}</td>
                  <td>{r.period_start} – {r.period_end}</td>
                  <td><Badge tone={r.status === 'paid' ? 'success' : 'info'}>{t(r.status === 'paid' ? 'tax.status.paid' : 'tax.status.filed')}</Badge></td>
                  <td className="num">{fmt(r.output_tax)}</td>
                  <td className="num">{fmt(r.input_tax)}</td>
                  <td className="num">{fmt(r.net_tax)}</td>
                  <td>{r.payment_date ? `${r.payment_date} · ${r.payment_account}` : '—'}</td>
                  <td className="num">
                    {r.status === 'filed' && (
                      <>
                        <button className="link" onClick={() => setPayFor(payFor === r.id ? '' : r.id!)}>{t(toUnits(r.net_tax) < 0n ? 'tax.recordRefund' : 'tax.pay')}</button>
                        {latest && <> · <button className="link" onClick={() => doUnfile(r)} disabled={busy}>{t('tax.unfile')}</button></>}
                      </>
                    )}
                  </td>
                </tr>
                {payFor === r.id && (
                  <tr>
                    <td colSpan={8}>
                      <div className="form-row">
                        <label>{t('tax.payDate')}<DatePicker value={payDate} onChange={setPayDate} ariaLabel={t('tax.payDate')} /></label>
                        <label className="grow">{t('tax.payAccount')}
                          <Combobox value={payAccount} onChange={setPayAccount} options={bankOpts} required placeholder={t('search.typeAcct')} />
                        </label>
                        <span className="muted">{t(toUnits(r.net_tax) < 0n ? 'tax.refundHint' : 'tax.payHint').replace('{amt}', fmtUnits(toUnits(r.net_tax) < 0n ? -toUnits(r.net_tax) : toUnits(r.net_tax)))}</span>
                        <button className="primary" onClick={() => doPay(r)} disabled={busy || !payAccount}>{t('tax.postPayment')}</button>
                      </div>
                    </td>
                  </tr>
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
    </>
  );
}

// ── Codes ─────────────────────────────────────────────────────────────────────

interface CodeForm extends TaxCodeInput {
  /** The code being edited; empty for a new one. */
  editing: string;
  group: boolean;
  in_use: boolean;
}

const blankForm = (group: boolean): CodeForm => ({
  editing: '', group, in_use: false, code: '', name: '', tax_type: 'GST', jurisdiction: '', rate: '',
  recoverable_pct: '1', sales_account: '', purchase_account: '', effective_from: '', effective_to: '',
  is_active: true, parts: group ? ['', ''] : [],
});

function Codes({ companyID, accounts }: { companyID: string; accounts: ChartAccount[] }) {
  const cur = useCompanyCurrencies(companyID);
  const { t } = useLang();
  const [codes, setCodes] = useState<TaxCode[]>([]);
  const [form, setForm] = useState<CodeForm | null>(null);
  /** The form as it was opened. */
  const [clean, setClean] = useState<CodeForm | null>(null);
  useLeaveGuard(!!form && differs(form, clean), newTab);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  /** Somebody else saved the code being edited. */
  const [conflict, setConflict] = useState(false);

  const opts = (type: string) => accounts
    .filter((a) => a.type === type && a.is_postable && a.is_active && !a.control_module && (!cur.ready || a.currency === cur.base))
    .map<ComboOption>((a) => ({ value: a.code, label: `${a.code} · ${a.name}` }));
  const liabOpts = useMemo(() => opts('liability'), [accounts, cur.base, cur.ready]); // eslint-disable-line react-hooks/exhaustive-deps
  const assetOpts = useMemo(() => opts('asset'), [accounts, cur.base, cur.ready]); // eslint-disable-line react-hooks/exhaustive-deps
  const singleOpts = useMemo<ComboOption[]>(() => codes.filter((c) => !c.is_group && c.is_active)
    .map((c) => ({ value: c.code, label: `${c.code} · ${c.name}`, hint: pct(c.rate) })), [codes]);

  async function reload(): Promise<TaxCode[] | undefined> {
    try {
      const list = (await listTaxCodes(companyID, true)) ?? [];
      setCodes(list);
      return list;
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }
  useEffect(() => { reload(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [companyID]);

  function open(f: CodeForm) {
    setError(''); setConflict(false);
    setForm(f);
    setClean(f);
  }
  function edit(c: TaxCode) {
    open({
      editing: c.code, group: !!c.is_group, in_use: !!c.in_use, code: c.code, name: c.name,
      tax_type: c.tax_type, jurisdiction: c.jurisdiction, rate: c.rate, recoverable_pct: c.recoverable_pct,
      sales_account: c.sales_account ?? '', purchase_account: c.purchase_account ?? '',
      effective_from: c.effective_from ?? '', effective_to: c.effective_to ?? '', is_active: c.is_active !== false,
      parts: (c.parts ?? []).map((p) => p.code), version: c.version,
    });
  }

  async function save() {
    if (!form) return;
    if (hasBadDate()) return setError(t('ui.date.invalid'));
    setError(''); setBusy(true);
    const { editing, group, in_use: _inUse, ...body } = form;
    if (group) {
      body.parts = (body.parts ?? []).filter(Boolean);
      delete body.tax_type; delete body.rate; delete body.recoverable_pct;
      delete body.sales_account; delete body.purchase_account; delete body.jurisdiction;
    } else {
      delete body.parts;
    }
    try {
      if (editing) await updateTaxCode(companyID, editing, body);
      else await createTaxCode(companyID, body);
      toast.success(t('tax.codeSaved'));
      setForm(null);
      await reload();
    } catch (e) {
      await reload();
      if (isConflict(e)) setConflict(true);
      else setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  const set = (patch: Partial<CodeForm>) => setForm((f) => (f ? { ...f, ...patch } : f));
  const fixed = !!form?.editing && form.in_use; // rate, type, province, share, parts
  const needsProvince = form && ['PST', 'RST'].includes(form.tax_type ?? '');

  return (
    <>
      <div className="form-row">
        <button onClick={() => open(blankForm(false))}>+ {t('tax.newCode')}</button>
        <button onClick={() => open(blankForm(true))}>+ {t('tax.newGroup')}</button>
        <span className="muted small">{t('tax.codesHint')}</span>
      </div>
      <ActionError text={error} />

      {form && (
        <div className="card tax-code-form">
          <h3>{form.editing ? `${t('tax.editCode')} ${form.editing}` : t(form.group ? 'tax.newGroup' : 'tax.newCode')}</h3>
          {conflict && <EditConflict onLoad={async () => {
            const c = (await reload())?.find((x) => x.code === form.editing);
            if (c) edit(c);
          }} />}
          {fixed && <p className="muted small">{t('tax.inUseHint')}</p>}
          <div className="form-row">
            <label>{t('tax.code')}<input value={form.code} disabled={!!form.editing} onChange={(e) => set({ code: e.target.value.toUpperCase() })} placeholder="GST5" className="w-120" /></label>
            <label className="grow">{t('tax.name')}<input value={form.name} onChange={(e) => set({ name: e.target.value })} /></label>
            {!form.group && (
              <>
                <label>{t('tax.type')}
                  <select value={form.tax_type} disabled={fixed} onChange={(e) => set({ tax_type: e.target.value, recoverable_pct: ['PST', 'RST'].includes(e.target.value) ? '0' : form.recoverable_pct })}>
                    {TYPES.map((x) => <option key={x} value={x}>{x}</option>)}
                  </select>
                </label>
                {needsProvince && (
                  <label>{t('tax.province')}
                    <input value={form.jurisdiction} disabled={fixed} onChange={(e) => set({ jurisdiction: e.target.value.toUpperCase() })} placeholder="BC" className="w-80" />
                  </label>
                )}
                <label>{t('tax.rate')}<input value={form.rate} disabled={fixed} onChange={(e) => set({ rate: e.target.value })} placeholder="0.05" className="w-80" /></label>
                <label>{t('tax.recoverable')}<input value={form.recoverable_pct} disabled={fixed || !!needsProvince} onChange={(e) => set({ recoverable_pct: e.target.value })} placeholder="1" className="w-80" /></label>
              </>
            )}
          </div>
          {form.group ? (
            <div className="form-row">
              {(form.parts ?? []).map((p, i) => (
                <label key={i} className="grow">{t('tax.part')} {i + 1}
                  <Combobox value={p} disabled={fixed} onChange={(v) => set({ parts: (form.parts ?? []).map((x, j) => (j === i ? v : x)) })} options={singleOpts} required ariaLabel={`${t('tax.part')} ${i + 1}`} />
                </label>
              ))}
              {!fixed && <button className="ghost" onClick={() => set({ parts: [...(form.parts ?? []), ''] })}>+ {t('tax.part')}</button>}
            </div>
          ) : (
            <div className="form-row">
              <label className="grow">{t('tax.salesAccount')}
                <Combobox value={form.sales_account ?? ''} onChange={(v) => set({ sales_account: v })} options={liabOpts} emptyLabel={t('tax.defaultAccount')} placeholder={t('tax.defaultAccount')} />
              </label>
              <label className="grow">{t('tax.purchaseAccount')}
                <Combobox value={form.purchase_account ?? ''} onChange={(v) => set({ purchase_account: v })} options={assetOpts} emptyLabel={t('tax.defaultAccount')} placeholder={t('tax.defaultAccount')} />
              </label>
            </div>
          )}
          <div className="form-row">
            <label>{t('tax.effectiveFrom')}<DatePicker value={form.effective_from ?? ''} onChange={(v) => set({ effective_from: v })} ariaLabel={t('tax.effectiveFrom')} /></label>
            <label>{t('tax.effectiveTo')}<DatePicker value={form.effective_to ?? ''} onChange={(v) => set({ effective_to: v })} ariaLabel={t('tax.effectiveTo')} /></label>
            <label className="check"><input type="checkbox" checked={form.is_active !== false} onChange={(e) => set({ is_active: e.target.checked })} /> {t('tax.active')}</label>
            <button className="primary" onClick={save} disabled={busy}>{t('tax.save')}</button>
            <button className="ghost" onClick={() => setForm(null)}>{t('tax.cancel')}</button>
          </div>
        </div>
      )}

      <table className="report">
        <thead>
          <tr>
            <th>{t('tax.code')}</th><th>{t('tax.name')}</th><th>{t('tax.type')}</th><th className="num">{t('tax.rate')}</th>
            <th className="num">{t('tax.recoverable')}</th><th>{t('tax.salesAccount')}</th><th>{t('tax.purchaseAccount')}</th>
            <th>{t('tax.effective')}</th><th>{t('doc.status')}</th><th />
          </tr>
        </thead>
        <tbody>
          {codes.map((c) => (
            <tr key={c.code} className={c.is_active === false ? 'muted' : ''}>
              <td>{c.code}</td>
              <td>{c.name}{c.is_group && c.parts ? <span className="muted small"> = {c.parts.map((p) => p.code).join(' + ')}</span> : null}</td>
              <td>{c.is_group ? t('tax.group') : `${c.tax_type}${c.jurisdiction && c.jurisdiction !== 'CRA' ? ` · ${c.jurisdiction}` : ''}`}</td>
              <td className="num">{pct(c.rate)}</td>
              <td className="num">{c.is_group ? '' : pct(c.recoverable_pct)}</td>
              <td>{c.sales_account || ''}</td>
              <td>{c.purchase_account || ''}</td>
              <td className="small">{c.effective_from || c.effective_to ? `${c.effective_from || '…'} – ${c.effective_to || '…'}` : ''}</td>
              <td>
                <Badge tone={c.is_active === false ? 'neutral' : 'success'}>{t(c.is_active === false ? 'tax.inactive' : 'tax.active')}</Badge>
                {c.in_use && <span className="muted small"> · {t('tax.inUse')}</span>}
              </td>
              <td className="num"><button className="link" onClick={() => edit(c)}>{t('tax.edit')}</button></td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
