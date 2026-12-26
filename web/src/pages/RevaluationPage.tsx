import { Fragment, useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { COLL, type DocKind, type Mod } from '../lib/docs';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { hasBadDate } from '../lib/validity';
import { usePageTitle } from '../lib/pageTitle';
import { addDays } from '../lib/reportPeriods';
import {
  getRevaluation, listRevaluations, postRevaluation, previewRevaluation, sumGain, undoRevaluation,
  type RevalDoc, type RevalLine, type RevalPreview, type RevalRun,
} from '../lib/revaluation';
import { useCompany } from '../lib/useCompany';
import { Badge, confirm, DatePicker, MessageBar, toast } from '../ui';
import ActionError from '../components/ActionError';

const DOC: Record<RevalDoc['type'], [Mod, DocKind]> = {
  invoice: ['ar', 'docs'], receipt: ['ar', 'payments'], credit: ['ar', 'credits'],
  bill: ['ap', 'docs'], payment: ['ap', 'payments'], vcredit: ['ap', 'credits'],
};
const amt = (s: string) => fmtUnits(toUnits(s));
const validRate = (s: string) => /^(\d+\.?\d*|\.\d+)$/.test(s.trim()) && Number(s) > 0;

/** A gain or a loss, told apart by its sign as well as its colour. */
function Gain({ units }: { units: bigint }) {
  return <span className={units < 0n ? 'ar-late' : units > 0n ? 'rv-gain' : ''}>{units > 0n ? '+' : ''}{fmtUnits(units)}</span>;
}

/** The balances of a revaluation; with onPick they can be ticked, with rates typed over. */
function Lines({ companyID, base, lines, onPick }: {
  companyID: string;
  base: string;
  lines: RevalLine[];
  onPick?: (key: string, on: boolean) => void;
}) {
  const { t } = useLang();
  const [open, setOpen] = useState<Record<string, boolean>>({});
  return (
    <div className="rv-scroll">
      <table className="report rv-lines">
        <thead>
          <tr>
            <th className="ar-check" />
            <th>{t('ledger.account')}</th>
            <th className="num">{t('reval.foreign')}</th>
            <th className="num">{t('reval.book')} ({base})</th>
            <th className="num">{t('ledger.rate')}</th>
            <th className="num">{t('reval.value')} ({base})</th>
            <th className="num">{t('reval.gain')}</th>
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => {
            const docs = l.documents ?? [];
            const name = `${l.account_code} · ${l.account_name}`;
            return (
              <Fragment key={l.key}>
                <tr className={l.included ? '' : 'rv-out'}>
                  <td className="ar-check">
                    <input type="checkbox" checked={l.included} disabled={!onPick} aria-label={`${name} ${l.currency}`}
                      onChange={(e) => onPick?.(l.key, e.target.checked)} />
                  </td>
                  <td>
                    {docs.length > 0
                      ? (
                        <button type="button" className="rv-open" aria-expanded={!!open[l.key]} onClick={() => setOpen((o) => ({ ...o, [l.key]: !o[l.key] }))}>
                          {open[l.key] ? <ChevronDown size={14} /> : <ChevronRight size={14} />} {name}
                          <span className="muted small"> · {t('reval.docs').replace('{n}', String(docs.length))}</span>
                        </button>
                      ) : name}
                    {l.residual && <div className="muted small">{t('reval.residualHint')}</div>}
                  </td>
                  <td className="num nowrap">{amt(l.foreign)} {l.currency}</td>
                  <td className="num">{amt(l.book)}</td>
                  <td className="num">{l.residual ? '' : l.rate || <span className="ar-late">{t('reval.noRate')}</span>}</td>
                  <td className="num">{l.residual || l.rate ? amt(l.value) : ''}</td>
                  <td className="num">{l.residual || l.rate ? <Gain units={toUnits(l.gain)} /> : ''}</td>
                </tr>
                {open[l.key] && docs.map((d) => {
                  const [mod, kind] = DOC[d.type];
                  return (
                    <tr key={d.id} className="rv-doc">
                      <td />
                      <td><Link to={`/c/${companyID}/${mod}/${COLL[mod][kind]}/${d.id}`}>{d.number}</Link> <span className="muted">· {d.date}{d.party && ` · ${d.party}`}</span></td>
                      <td className="num nowrap">{amt(d.open)}</td>
                      <td className="num">{amt(d.book)}</td>
                      <td />
                      <td className="num">{l.rate ? amt(d.value) : ''}</td>
                      <td className="num">{l.rate ? <Gain units={toUnits(d.gain)} /> : ''}</td>
                    </tr>
                  );
                })}
              </Fragment>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

/**
 * Period-end revaluation of foreign balances (docs/fx-revaluation.md): what
 * the open documents and the accounts are worth at the closing rate, posted
 * on the date and taken back the next day.
 */
export default function RevaluationPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company } = useCompany(companyID);
  const admin = ['owner', 'admin', 'sysadmin'].includes(company?.Role ?? '');
  usePageTitle(t('nav.revaluation'), company?.Name);

  // The month that ended last.
  const [date, setDate] = useState(() => addDays(`${todayStr().slice(0, 7)}-01`, -1));
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [picks, setPicks] = useState<Record<string, boolean>>({});
  const [p, setP] = useState<RevalPreview | null>(null);
  const [loading, setLoading] = useState(false);
  const [runs, setRuns] = useState<RevalRun[] | null>(null);
  const [shown, setShown] = useState<RevalRun | null>(null);
  const [round, setRound] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const msg = (e: unknown) => (e instanceof Error ? e.message : t('common.loadFailed'));

  // Only rates that are numbers are asked for; the others show as wrong.
  const rates = useMemo(() => Object.fromEntries(Object.entries(typed).filter(([, r]) => validRate(r)).map(([c, r]) => [c, r.trim()])), [typed]);
  const rateKey = JSON.stringify(rates);
  useEffect(() => {
    if (!date) return;
    let live = true;
    setLoading(true);
    const wait = setTimeout(() => {
      previewRevaluation(companyID, date, rates)
        .then((x) => {
          if (!live) return;
          setP(x);
          setError('');
        })
        .catch((e) => {
          if (!live) return;
          setP(null);
          setError(msg(e));
        })
        .finally(() => live && setLoading(false));
    }, 300);
    return () => {
      live = false;
      clearTimeout(wait);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, date, rateKey, round]);

  const loadRuns = useCallback(() => {
    listRevaluations(companyID).then((r) => setRuns(r ?? [])).catch((e) => setError(msg(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);
  useEffect(loadRuns, [loadRuns]);

  function pickDate(d: string) {
    setDate(d);
    setTyped({});
    setPicks({});
    setP(null);
  }

  const lines = useMemo(() => (p?.lines ?? []).map((l) => ({ ...l, included: picks[l.key] ?? l.included })), [p, picks]);
  const currencies = [...new Set(lines.filter((l) => !l.residual).map((l) => l.currency))];
  const inc = lines.filter((l) => l.included);
  const unrealized = sumGain(inc.filter((l) => !l.residual));
  const residual = sumGain(inc.filter((l) => l.residual));
  const badRate = currencies.find((c) => (typed[c] ?? '') !== '' && !validRate(typed[c]));
  const noRate = inc.find((l) => !l.residual && !l.rate)?.currency;
  const existing = runs?.find((r) => r.id === p?.existing);
  const moves = inc.some((l) => toUnits(l.gain) !== 0n);
  const ready = !!p && !loading && !busy && !p.existing && !p.problem && !badRate && !noRate && inc.length > 0;

  async function post() {
    if (!p) return;
    if (hasBadDate()) return setError(t('ui.date.invalid'));
    const body = t(unrealized !== 0n || moves ? 'reval.confirmBody' : 'reval.confirmZero')
      .replace('{date}', p.date).replace('{next}', p.reversal_date)
      .replace('{amt}', `${fmtUnits(unrealized + residual)} ${p.base}`);
    if (!(await confirm({ title: t('reval.confirm').replace('{date}', p.date), body, confirmLabel: t('reval.post') }))) return;
    setBusy(true);
    setError('');
    try {
      const run = await postRevaluation(companyID, {
        date: p.date,
        rates,
        include: lines.filter((l) => l.included).map((l) => l.key),
        exclude: lines.filter((l) => !l.included).map((l) => l.key),
        expected: plainUnits(unrealized + residual, 4),
      });
      toast.success(t('reval.posted').replace('{date}', run.date));
      setShown(run);
      setTyped({});
      setPicks({});
    } catch (e) {
      setError(msg(e));
    } finally {
      setBusy(false);
      setRound((n) => n + 1);
      loadRuns();
    }
  }

  async function undo(r: RevalRun) {
    if (!(await confirm({ title: t('reval.undoTitle').replace('{date}', r.date), body: t('reval.undoBody'), confirmLabel: t('reval.undo'), danger: true }))) return;
    setBusy(true);
    setError('');
    try {
      await undoRevaluation(companyID, r.id);
      toast.success(t('reval.undone').replace('{date}', r.date));
      setShown(null);
      // Ready to be done again.
      if (r.date === date) setRound((n) => n + 1);
      else pickDate(r.date);
      loadRuns();
    } catch (e) {
      setError(msg(e));
    } finally {
      setBusy(false);
    }
  }

  async function show(r: RevalRun) {
    if (shown?.id === r.id) {
      setShown(null);
      return;
    }
    try {
      setShown(await getRevaluation(companyID, r.id));
    } catch (e) {
      setError(msg(e));
    }
  }

  const entry = (id: string, key: TKey) => id && <Link to={`/c/${companyID}/entries/${id}`}>{t(key)}</Link>;
  return (
    <div className="page">
      <main className="content fx-page rv-page">
        <div className="ops-head"><h2>{t('nav.revaluation')}</h2></div>
        <p className="muted small rv-intro">{t('reval.intro')}</p>
        <ActionError text={error} />

        <section className="card list-card">
          <div className="entry-head rv-head">
            <div className="fld">
              <span>{t('reval.date')}</span>
              <DatePicker value={date} onChange={pickDate} ariaLabel={t('reval.date')} />
            </div>
            {currencies.map((c) => {
              const l = lines.find((x) => x.currency === c && !x.residual);
              const own = typed[c] ?? '';
              return (
                <div className="fld fx-rate" key={c}>
                  <span>{t('rate.label').replace('{cur}', c).replace('{base}', p?.base ?? '')}</span>
                  <input className={`num ${own && !validRate(own) ? 'invalid' : ''}`} inputMode="decimal" autoComplete="off"
                    aria-label={`${t('ledger.rate')} ${c}`} value={c in typed ? own : l?.rate ?? ''} disabled={!!p?.existing}
                    onChange={(e) => setTyped((x) => ({ ...x, [c]: e.target.value.replace(/,/g, '') }))}
                    onBlur={() => { if (c in typed && !own.trim()) setTyped(({ [c]: _, ...rest }) => rest); }} />
                  <small className="muted">
                    {c in typed ? <button type="button" className="link" onClick={() => setTyped(({ [c]: _, ...rest }) => rest)}>{t('reval.closing')}</button>
                      : l?.rate_date ? t('reval.rateOf').replace('{date}', l.rate_date)
                        : <span className="ar-late">{t('ledger.rateMissing')}</span>}
                  </small>
                </div>
              );
            })}
          </div>

          {p?.existing && (
            <MessageBar tone="info" key={p.existing}
              action={admin && existing ? { label: t('reval.undo'), onClick: () => undo(existing) } : undefined}>
              {t(existing?.stale ? 'reval.existingStale' : 'reval.existing').replace('{date}', p.date)}
            </MessageBar>
          )}
          {p && !p.existing && p.problem && (
            <MessageBar tone="warning" key={p.problem}>
              {t(p.problem === 'fx.period_not_open' ? 'reval.closed' : 'reval.nextClosed').replace('{date}', p.date).replace('{next}', p.reversal_date)}
            </MessageBar>
          )}
          {(p?.undeposited ?? []).length > 0 && (
            <MessageBar tone="warning">
              {t('reval.undeposited').replace('{amt}', p!.undeposited!.map((u) => `${amt(u.amount)} ${u.currency}`).join(', '))}{' '}
              <Link to={`/c/${companyID}/bank`}>{t('nav.bankAccounts')}</Link>
            </MessageBar>
          )}

          {!p && loading && <p className="muted">{t('common.loading')}</p>}
          {p && lines.length === 0 && <p className="muted">{t('reval.nothing').replace('{date}', p.date)}</p>}
          {p && lines.length > 0 && (
            <>
              <Lines companyID={companyID} base={p.base} lines={lines}
                onPick={p.existing ? undefined : (k, on) => setPicks((x) => ({ ...x, [k]: on }))} />
              <div className="rv-foot">
                <p className="muted small">{t('reval.untickedHint')}</p>
                <div className="doc-tax">
                  <div className="doc-tax-row"><span className="lbl">{t('reval.unrealized')}</span><span className="amt"><Gain units={unrealized} /></span></div>
                  {residual !== 0n && <div className="doc-tax-row"><span className="lbl">{t('reval.residual')}</span><span className="amt"><Gain units={residual} /></span></div>}
                  <div className="doc-tax-row total"><span className="lbl">{t('reval.total')}</span><b className="amt"><Gain units={unrealized + residual} /> {p.base}</b></div>
                </div>
              </div>
              {!p.existing && (
                <div className="entry-actions">
                  <span className="muted small">
                    {!admin ? t('reval.adminOnly') : badRate ? t('rate.bad') : noRate ? t('reval.needRate').replace('{cur}', noRate)
                      : t('reval.willPost').replace('{date}', p.date).replace('{next}', p.reversal_date)}
                  </span>
                  {admin && <button className="primary" disabled={!ready} onClick={post}>{busy ? t('ledger.posting') : t('reval.post')}</button>}
                </div>
              )}
            </>
          )}
        </section>

        {!!runs?.length && (
          <section className="card list-card">
            <div className="ops-head"><h2>{t('reval.history')}</h2></div>
            <table className="report">
              <thead>
                <tr>
                  <th>{t('reval.date')}</th><th>{t('period.status')}</th><th className="num">{t('reval.gain')}</th>
                  <th>{t('reval.entries')}</th><th>{t('reval.by')}</th><th />
                </tr>
              </thead>
              <tbody>
                {runs.map((r) => (
                  <Fragment key={r.id}>
                    <tr className={r.status === 'undone' ? 'rv-out' : ''}>
                      <td className="nowrap">{r.date}</td>
                      <td>
                        {r.status === 'undone' ? <Badge tone="neutral">{t('reval.status.undone')}</Badge>
                          : r.stale ? <Badge tone="warning" title={t('reval.staleHint')}>{t('reval.status.stale')}</Badge>
                            : <Badge tone="success">{t('reval.status.active')}</Badge>}
                      </td>
                      <td className="num"><Gain units={toUnits(r.unrealized) + toUnits(r.residual)} /></td>
                      <td className="rv-links">
                        {entry(r.entry_id, 'reval.entry')} {entry(r.reversal_entry_id, 'reval.reversal')} {entry(r.residual_entry_id, 'reval.residualEntry')}
                        {!r.entry_id && !r.residual_entry_id && <span className="muted">{t('reval.noEntry')}</span>}
                      </td>
                      <td className="muted">{r.created_by_name}</td>
                      <td className="num nowrap">
                        <button type="button" className="link" onClick={() => show(r)}>{t(shown?.id === r.id ? 'reval.hide' : 'reval.view')}</button>
                        {admin && r.status === 'active' && <> · <button type="button" className="link" disabled={busy} onClick={() => undo(r)}>{t('reval.undo')}</button></>}
                      </td>
                    </tr>
                    {shown?.id === r.id && shown.lines && (
                      <tr className="journal-detail"><td colSpan={6}><Lines companyID={companyID} base={shown.base} lines={shown.lines} /></td></tr>
                    )}
                  </Fragment>
                ))}
              </tbody>
            </table>
          </section>
        )}
      </main>
    </div>
  );
}
