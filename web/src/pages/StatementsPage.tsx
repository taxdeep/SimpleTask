import { useEffect, useMemo, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { Download, Pencil, Printer } from 'lucide-react';
import ActionError from '../components/ActionError';
import StatementNoteDialog from '../components/StatementNoteDialog';
import { listParties, RequestError } from '../lib/api';
import { safeName, save } from '../lib/exportSheet';
import { todayStr } from '../lib/fiscalYear';
import { textIn, useLang, type Language, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { PRESETS, presetRange, type Preset } from '../lib/reportPeriods';
import { statementsPdf, type CustomerStatement, type StatementBalance } from '../lib/statementPdf';
import { getStatement, getStatementNote, statementBalances, type StatementNote } from '../lib/statements';
import { getItem, setItem } from '../lib/storage';
import type { Party } from '../lib/types';
import { useCompany } from '../lib/useCompany';
import { usePdfFrame } from '../lib/usePdfFrame';
import { Button, DatePicker, EmptyState, MessageBar, PartySelector, Segmented, Select } from '../ui';

/** ?party=all: every customer with a balance, in one file. */
const ALL = 'all';
/** Statements asked for at the same time. */
const AT_ONCE = 4;
const isDay = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s);
const langKey = (companyID: string) => `citus.statement.lang.${companyID}`;

/**
 * Customer statements: pick a customer, or all with a balance, and see the
 * page as it will be printed or saved. The settings live in the URL; the
 * statement has a language of its own, for the customer who reads it.
 */
export default function StatementsPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company, loaded } = useCompany(companyID);
  const [params, setParams] = useSearchParams();
  usePageTitle(t('nav.statements'), company?.Name);

  const party = params.get('party') ?? '';
  const type = params.get('type') === 'open' ? 'open' : 'activity';
  const preset: Preset = PRESETS.find((p) => p === params.get('period')) ?? 'last_month';
  const range = presetRange(preset, todayStr(), company?.FiscalYearStart);
  const to = (preset === 'custom' && params.get('to')) || range.to;
  // Open items have only a last day, so any first day will do.
  const first = (preset === 'custom' && params.get('from')) || range.from;
  const from = type === 'open' && first > to ? to : first;
  const valid = isDay(from) && isDay(to) && from <= to;
  const [lang, setLang] = useState<Language>(() => (getItem(langKey(companyID)) === 'zh' ? 'zh' : 'en'));

  function patch(p: Record<string, string>) {
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      for (const [k, v] of Object.entries(p)) {
        if (v) next.set(k, v);
        else next.delete(k);
      }
      return next;
    }, { replace: true });
  }

  const [error, setError] = useState('');
  const text = (e: unknown) => (e instanceof RequestError && e.code === 'ar.not_found' ? t('cst.unknown') : e instanceof Error ? e.message : t('common.loadFailed'));
  const [parties, setParties] = useState<Party[]>([]);
  const [note, setNote] = useState<StatementNote | null>(null);
  const [editing, setEditing] = useState(false);
  useEffect(() => {
    listParties(companyID, 'customer').then((x) => setParties(x ?? [])).catch((e) => setError(text(e)));
    getStatementNote(companyID).then(setNote).catch((e) => setError(text(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // ── Who has a balance on the last day ──
  const [owing, setOwing] = useState<{ to: string; list: StatementBalance[] } | null>(null);
  useEffect(() => {
    if (!loaded || !isDay(to)) return;
    let live = true;
    statementBalances(companyID, to).then((list) => live && setOwing({ to, list })).catch((e) => live && setError(text(e)));
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, loaded, to]);
  const list = owing?.to === to ? owing.list : null;

  // ── The statements themselves ──
  const all = party === ALL;
  const ids = useMemo(() => (all ? list?.map((x) => x.id) ?? null : party ? [party] : []), [all, party, list]);
  const [got, setGot] = useState<{ key: string; statements: CustomerStatement[]; failed: string[] } | null>(null);
  const [done, setDone] = useState(0);
  const key = JSON.stringify([ids, from, to]);
  useEffect(() => {
    if (!loaded || !valid || !ids?.length) return;
    let live = true;
    setDone(0);
    setError('');
    const out: (CustomerStatement | null)[] = ids.map(() => null);
    let last: unknown;
    let next = 0;
    const work = async () => {
      while (live && next < ids.length) {
        const i = next++;
        try {
          out[i] = await getStatement(companyID, ids[i], from, to);
        } catch (e) {
          last = e;
        }
        if (live) setDone((n) => n + 1);
      }
    };
    Promise.all(Array.from({ length: Math.min(AT_ONCE, ids.length) }, work)).then(() => {
      if (!live) return;
      const statements = out.filter((x) => x !== null);
      if (!statements.length) setError(text(last));
      setGot({ key, statements, failed: ids.filter((_, i) => !out[i]) });
    });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, loaded, valid, key]);

  // Only the statements asked for are shown, printed or saved: never those of the last choice.
  const now = valid && ids?.length && got?.key === key ? got : null;
  const pdf = useMemo(() => (now?.statements.length && company && note ? statementsPdf(now.statements, {
    company: { name: company.Name, address: company.Address ?? '', taxID: company.TaxID ?? '' }, type, note: note.statement_note, t: textIn(lang),
  }) : null), [now, company, note, type, lang]);
  const { frame, src, print } = usePdfFrame(pdf);
  const nameOf = (id: string) => list?.find((x) => x.id === id)?.name ?? parties.find((x) => x.id === id)?.name ?? '';
  function download() {
    if (!pdf || !now) return;
    const who = all ? company?.Name ?? '' : now.statements[0].party.name;
    save(`${safeName(`${textIn(lang)('cst.one')} - ${who} - ${to}`)}.pdf`, new Blob([pdf], { type: 'application/pdf' }));
  }

  const loading = valid && !!party && !now && !error && (ids === null || ids.length > 0);
  const canNote = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');
  const pick = (id: string, name: string, amounts: string[]) => (
    <li key={id}>
      <button type="button" className={`cst-who${party === id ? ' on' : ''}`} aria-pressed={party === id} onClick={() => patch({ party: id })}>
        <span className="cst-name" title={name}>{name}</span>
        <span className="cst-amts">{amounts.map((a) => <span key={a}>{a}</span>)}</span>
      </button>
    </li>
  );

  return (
    <div className="page">
      <main className="content cst-page">
        <header className="page-head">
          <h1>{t('nav.statements')}</h1>
          <div className="grow" />
          <Button icon={Download} disabled={!pdf} onClick={download}>{t('print.save')}</Button>
          <Button variant="primary" icon={Printer} disabled={!pdf} onClick={print}>{t('report.print')}</Button>
        </header>
        <section className="card report-filters">
          <div className="report-filter"><span>{t('cst.type')}</span>
            <Segmented value={type} onChange={(v) => patch({ type: v === 'open' ? 'open' : '' })} ariaLabel={t('cst.type')}
              options={[{ value: 'activity', label: t('cst.type.activity') }, { value: 'open', label: t('cst.type.open') }]} />
          </div>
          <label className="report-filter"><span>{t('report.period')}</span>
            <Select value={preset} ariaLabel={t('report.period')} onChange={(v) => patch(v === 'custom' ? { period: v, from, to } : { period: v, from: '', to: '' })}
              options={PRESETS.map((p) => ({ value: p, label: t(`report.preset.${p}` as TKey) }))} />
          </label>
          {type === 'activity' && (
            <label className="report-filter report-filter-date"><span>{t('report.from')}</span>
              <DatePicker value={from} onChange={(v) => patch({ period: 'custom', from: v, to })} ariaLabel={t('report.from')} />
            </label>
          )}
          <label className="report-filter report-filter-date"><span>{t(type === 'open' ? 'cst.asOf' : 'report.to')}</span>
            <DatePicker value={to} onChange={(v) => patch({ period: 'custom', from: first, to: v })} ariaLabel={t(type === 'open' ? 'cst.asOf' : 'report.to')} />
          </label>
          <div className="report-filter"><span>{t('cst.lang')}</span>
            <Segmented value={lang} onChange={(v) => { setLang(v as Language); setItem(langKey(companyID), v); }} ariaLabel={t('cst.lang')}
              options={[{ value: 'en', label: t('lang.en') }, { value: 'zh', label: t('lang.zh') }]} />
          </div>
          {canNote && note && <div className="report-filter"><Button icon={Pencil} onClick={() => setEditing(true)}>{t('cst.note')}</Button></div>}
        </section>

        <ActionError text={valid ? error : t('report.badDates')} />
        {!!now?.failed.length && !!now.statements.length && (
          <div className="notice-gap"><MessageBar tone="warning">{t('cst.failed').replace('{n}', String(now.failed.length)).replace('{names}', now.failed.map(nameOf).join(', '))}</MessageBar></div>
        )}
        <div className="cst-body">
          <section className="card cst-list">
            <label className="report-filter"><span>{t('aging.customer')}</span>
              <PartySelector value={all ? '' : party} onChange={(v) => patch({ party: v })} parties={parties} ariaLabel={t('aging.customer')} />
            </label>
            <h2>{t('cst.withBalance').replace('{d}', to)}</h2>
            {!list && !error && valid && <p className="muted">{t('common.loading')}</p>}
            {list?.length === 0 && <p className="muted">{t('cst.none')}</p>}
            {!!list?.length && (
              <ul>
                {list.length > 1 && pick(ALL, t('cst.all').replace('{n}', String(list.length)), [])}
                {list.map((x) => pick(x.id, x.name, x.balances.map((b) => `${fmtUnits(toUnits(b.balance))} ${b.currency}`)))}
              </ul>
            )}
          </section>
          <section className="cst-view" aria-label={t('cst.preview')} aria-busy={loading}>
            {loading && <p className="muted" role="status">{ids && ids.length > 1 ? t('cst.loading').replace('{i}', String(done)).replace('{n}', String(ids.length)) : t('common.loading')}</p>}
            {!party && <EmptyState kind="none" title={t('cst.pick')} />}
            {all && list?.length === 0 && <EmptyState kind="none" title={t('cst.none')} />}
            {src && pdf && <iframe ref={frame} src={src} title={t('cst.preview')} />}
          </section>
        </div>
        {editing && note && <StatementNoteDialog companyID={companyID} note={note} onSaved={setNote} onClose={() => setEditing(false)} />}
      </main>
    </div>
  );
}
