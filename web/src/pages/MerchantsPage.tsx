import { useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, BookOpen, Merge, Trash2, X } from 'lucide-react';
import LoadProblem from '../components/LoadProblem';
import Combobox from '../components/Combobox';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { listTaxCodes } from '../lib/api';
import { useNeeded } from '../lib/needed';
import { useLang } from '../lib/i18n';
import {
  adoptMerchants, deleteMerchantRule, mergeMerchants, merchantCandidates, merchantMemory, saveMerchantRule, splitMerchantName,
  type MerchantCandidate, type MerchantMemory, type MerchantRule,
} from '../lib/intake';
import { usePageTitle } from '../lib/pageTitle';
import { taxOptions } from '../lib/partyLabel';
import { useCompany } from '../lib/useCompany';
import { confirm, Dialog, MessageBar, toast } from '../ui';

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

type Row = MerchantCandidate & { from: string; ticked: boolean };
/** Ticked beforehand: always one account, and a name the bank prints or seen more than once. */
const candidateRow = (c: MerchantCandidate): Row => ({ ...c, from: c.merchant, ticked: c.count === c.total && (c.printed || c.total > 1) });

/** What smart entry remembers about merchants: seen, changed, merged and learned here. */
export default function MerchantsPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company } = useCompany(companyID);
  const canEdit = !!company?.Role && company.Role !== 'viewer';
  usePageTitle(t('merchant.title'));

  const [m, setM] = useState<MerchantMemory | null>(null);
  const [rows, setRows] = useState<Row[] | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [find, setFind] = useState('');
  const [merging, setMerging] = useState('');
  const [into, setInto] = useState('');

  const chart = useChartAccounts(companyID);
  const { accounts } = chart;
  const options = useMemo(() => postableOptions(accounts, { bank: false }), [accounts]);
  const codes = useNeeded(async () => taxOptions((await listTaxCodes(companyID)) ?? []), [] as ReturnType<typeof taxOptions>, [companyID]);
  const { data: taxes } = codes;
  useEffect(() => {
    let live = true;
    setM(null);
    setRows(null);
    setError('');
    setFind('');
    merchantMemory(companyID).then((x) => live && setM(x)).catch((e) => live && setError(message(e)));
    return () => { live = false; };
  }, [companyID]);

  async function act(fn: () => Promise<MerchantMemory>, done?: string) {
    setBusy(true);
    setError('');
    try {
      setM(await fn());
      if (done) toast.success(done);
      return true;
    } catch (e) {
      setError(message(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  const save = (r: MerchantRule, change: Partial<MerchantRule>) => {
    const { merchant, direction, account_code, tax_code } = { ...r, ...change };
    act(() => saveMerchantRule(companyID, { merchant, direction, account_code, tax_code }), t('merchant.saved'));
  };
  async function forget(r: MerchantRule) {
    if (await confirm({ title: t('merchant.deleteAsk').replace('{n}', r.merchant), body: t('merchant.deleteBody'), confirmLabel: t('merchant.delete'), danger: true })) act(() => deleteMerchantRule(companyID, r.merchant, r.direction));
  }
  async function split(alias: string) {
    if (await confirm({ title: t('merchant.splitAsk').replace('{n}', alias), body: t('merchant.splitBody'), confirmLabel: t('merchant.split') })) act(() => splitMerchantName(companyID, alias));
  }
  async function merge() {
    if (into && await act(() => mergeMerchants(companyID, merging, into), t('merchant.merged'))) setMerging('');
  }
  async function learn() {
    setBusy(true);
    setError('');
    try {
      setRows(((await merchantCandidates(companyID)) ?? []).map(candidateRow));
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const chosen = (rows ?? []).filter((r) => r.ticked);
  async function adopt() {
    const list = chosen.map(({ merchant, direction, account_code, tax_code, from }) => ({ merchant, direction, account_code, tax_code, from }));
    let n = 0;
    const ok = await act(async () => {
      const r = await adoptMerchants(companyID, list);
      n = r.added;
      return r.memory;
    });
    if (!ok) return;
    toast.success(t('merchant.added').replace('{n}', String(n)));
    // Those not added stay as they were changed.
    setRows((l) => (l ?? []).filter((r) => !r.ticked));
  }
  const set = (i: number, change: Partial<Row>) => setRows((l) => (l ?? []).map((r, n) => (n === i ? { ...r, ...change } : r)));

  const all = m?.rules ?? [];
  const names = (merchant: string) => (m?.names ?? []).filter((n) => n.merchant === merchant).map((n) => n.alias);
  const wanted = find.trim().toUpperCase();
  const label = (code: string) => options.find((a) => a.value === code)?.label ?? code;
  const shown = all.filter((r) => !wanted || [r.merchant, ...names(r.merchant), label(r.account_code).toUpperCase()].some((x) => x.includes(wanted)));
  const merchants = [...new Set(all.map((r) => r.merchant))];

  return (
    <div className="page">
      <main className="content ik-page mr-page">
        <header className="page-head">
          <Link to={`/c/${companyID}/intake`} className="back-link"><ArrowLeft size={16} /> {t('intake.title')}</Link>
          <h1>{t('merchant.title')}</h1>
          <div className="grow" />
          {canEdit && !rows && <button type="button" className="act" disabled={busy || !m} onClick={learn}><BookOpen size={14} /> {t('merchant.learn')}</button>}
        </header>
        <p className="muted ik-intro">{t('merchant.intro')}</p>
        <LoadProblem of={[chart, codes]} optional />
        {error && <MessageBar key={error} tone="error" onDismiss={() => setError('')}>{error}</MessageBar>}

        {rows && (
          <section className="card list-card mr-learn">
            <div className="ops-head">
              <h2>{t('merchant.learn')}</h2>
              <div className="grow" />
              <button type="button" className="ghost" onClick={() => setRows(null)}>{t('merchant.close')}</button>
              {rows.length > 0 && <button type="button" className="primary" disabled={busy || chosen.length === 0} onClick={adopt}>{t('merchant.add').replace('{n}', String(chosen.length))}</button>}
            </div>
            <p className="muted small">{t('merchant.learnHint')}</p>
            {rows.length === 0 ? <p>{t('merchant.learnNone')}</p> : (
              <table className="report mr-table">
                <thead>
                  <tr>
                    <th className="ar-check"><input type="checkbox" aria-label={t('merchant.all')} checked={chosen.length === rows.length} onChange={(e) => setRows(rows.map((r) => ({ ...r, ticked: e.target.checked })))} /></th>
                    <th>{t('merchant.name')}</th><th>{t('merchant.way')}</th><th>{t('ledger.account')}</th><th>{t('doc.tax')}</th>
                    <th className="num">{t('merchant.times')}</th><th>{t('merchant.last')}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r, i) => (
                    <tr key={`${r.direction} ${r.from}`}>
                      <td className="ar-check"><input type="checkbox" aria-label={r.from} checked={r.ticked} onChange={(e) => set(i, { ticked: e.target.checked })} /></td>
                      <td className="mr-name">
                        <input value={r.merchant} maxLength={100} aria-label={`${t('merchant.name')} ${r.from}`} onChange={(e) => set(i, { merchant: e.target.value })} />
                        <div className="small muted">{r.example}{!r.printed && <span className="ik-why"> · {t('merchant.typed')}</span>}</div>
                      </td>
                      <td className="nowrap">{t(`merchant.${r.direction}`)}</td>
                      <td className="mr-account">
                        <Combobox value={r.account_code} options={options} ariaLabel={`${t('ledger.account')} ${r.from}`} onChange={(v) => v && set(i, { account_code: v })} />
                        {r.count < r.total && <div className="small ik-why">{t('merchant.mixed')} ({r.count}/{r.total})</div>}
                      </td>
                      <td className="mr-tax"><Combobox value={r.tax_code} options={taxes} emptyLabel={t('intake.noTax')} placeholder={t('intake.noTax')} ariaLabel={`${t('doc.tax')} ${r.from}`} onChange={(v) => set(i, { tax_code: v })} /></td>
                      <td className="num">{r.total}</td>
                      <td className="nowrap">{r.last}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>
        )}

        {m && (
          <section className="card list-card">
            {all.length > 8 && <input type="search" className="mr-find" value={find} placeholder={t('merchant.search')} aria-label={t('merchant.search')} onChange={(e) => setFind(e.target.value)} />}
            <table className="report mr-table">
              <thead>
                <tr>
                  <th>{t('merchant.name')}</th><th>{t('merchant.way')}</th><th>{t('ledger.account')}</th><th>{t('doc.tax')}</th>
                  <th className="num">{t('merchant.uses')}</th><th>{t('merchant.source')}</th><th>{t('merchant.updated')}</th><th />
                </tr>
              </thead>
              <tbody>
                {shown.length === 0 && <tr><td colSpan={8} className="muted">{t(all.length ? 'merchant.noMatch' : 'merchant.empty')}</td></tr>}
                {shown.map((r, i) => {
                  const first = shown[i - 1]?.merchant !== r.merchant;
                  const who = `${r.merchant} ${t(`merchant.${r.direction}`)}`;
                  return (
                    <tr key={who} className={first ? '' : 'mr-same'}>
                      <td className="mr-name">
                        {first && <b>{r.merchant}</b>}
                        {first && names(r.merchant).length > 0 && (
                          <div className="small muted mr-also">{t('merchant.also')}
                            {names(r.merchant).map((n) => (
                              <span key={n}>{n}{canEdit && <button type="button" className="ghost" disabled={busy} title={t('merchant.split')} aria-label={`${t('merchant.split')} ${n}`} onClick={() => split(n)}><X size={14} /></button>}</span>
                            ))}
                          </div>
                        )}
                      </td>
                      <td className="nowrap">{t(`merchant.${r.direction}`)}</td>
                      <td className="mr-account">
                        {canEdit ? <Combobox value={r.account_code} options={options} disabled={busy} placeholder={r.account_code} ariaLabel={`${t('ledger.account')} ${who}`} onChange={(v) => { if (v && v !== r.account_code) save(r, { account_code: v }); }} /> : label(r.account_code)}
                        {!r.usable && <div className="small ik-why">{t('merchant.unusable')}</div>}
                      </td>
                      <td className="mr-tax">
                        {canEdit ? <Combobox value={r.tax_code} options={taxes} disabled={busy || !r.usable} emptyLabel={t('intake.noTax')} placeholder={t('intake.noTax')} ariaLabel={`${t('doc.tax')} ${who}`} onChange={(v) => { if (v !== r.tax_code) save(r, { tax_code: v }); }} /> : r.tax_code}
                      </td>
                      <td className="num">{r.uses}</td>
                      <td className="nowrap small">{t(`merchant.from.${r.source}`)}</td>
                      <td className="nowrap small muted">{new Date(r.updated_at).toLocaleDateString('sv-SE')}</td>
                      <td className="ops-actions">
                        {canEdit && first && merchants.length > 1 && (
                          <button type="button" className="ghost" disabled={busy} title={t('merchant.merge')} aria-label={`${t('merchant.merge')} ${r.merchant}`} onClick={() => { setMerging(r.merchant); setInto(''); setError(''); }}><Merge size={14} /></button>
                        )}
                        {canEdit && <button type="button" className="ghost danger" disabled={busy} title={t('merchant.delete')} aria-label={`${t('merchant.delete')} ${who}`} onClick={() => forget(r)}><Trash2 size={14} /></button>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </section>
        )}

        <Dialog open={!!merging} size="sm" title={t('merchant.mergeTitle').replace('{n}', merging)} busy={busy} error={error} onClose={() => setMerging('')}
          primary={{ label: t('merchant.mergeDo'), onClick: merge, loading: busy }}>
          <label>{t('merchant.mergeInto')}
            <Combobox value={into} onChange={setInto} placeholder={t('merchant.pick')} ariaLabel={t('merchant.pick')}
              options={merchants.filter((x) => x !== merging).map((x) => ({ value: x, label: x, hint: label(all.find((r) => r.merchant === x)?.account_code ?? '') }))} />
          </label>
          <p className="muted small">{t('merchant.mergeBody').replaceAll('{n}', merging)}</p>
        </Dialog>
      </main>
    </div>
  );
}
