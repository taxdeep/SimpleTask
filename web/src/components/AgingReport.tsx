import { Fragment, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronDown, ChevronRight, ChevronsDownUp, ChevronsUpDown, RefreshCw } from 'lucide-react';
import { BUCKETS, aging, openDocs, type AgingGroup, type OpenDoc } from '../lib/aging';
import { useLang, type TKey } from '../lib/i18n';
import type { SheetRow } from '../lib/exportSheet';
import { usePageTitle } from '../lib/pageTitle';
import { fmtUnits } from '../lib/money';
import { todayStr } from '../lib/fiscalYear';
import ReportActions, { type ReportFile } from './ReportActions';
import { IconButton } from '../ui';
import type { Company } from '../lib/types';
import ActionError from './ActionError';

/**
 * A/R or A/P aging summary: what each customer owes (or each vendor is
 * owed), split by how far past the due date it is. Balances are today's, so
 * the report is as of today; each currency is a block of its own. A party
 * row opens to its documents.
 */
export default function AgingReport({ companyID, company, kind }: { companyID: string; company?: Company; kind: 'ar' | 'ap' }) {
  const { t } = useLang();
  const today = todayStr();
  const [docs, setDocs] = useState<OpenDoc[] | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [tick, setTick] = useState(0);
  const [open, setOpen] = useState<Set<string>>(new Set());

  useEffect(() => {
    let alive = true;
    setError('');
    setLoading(true);
    openDocs(companyID, kind)
      .then((d) => alive && setDocs(d))
      .catch((e) => alive && setError(e instanceof Error ? e.message : t('common.loadFailed')))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, kind, tick]);

  const groups: AgingGroup[] = useMemo(() => (docs ? aging(docs, today, t('aging.noName')) : []), [docs, today, t]);
  const rowId = (cur: string, party: string) => `${cur}|${party}`;
  const allIds = groups.flatMap((g) => g.rows.map((r) => rowId(g.currency, r.id)));
  // The unapplied-credits column appears only when there are any.
  const cols = BUCKETS.filter((b) => b !== 'unapplied' || groups.some((g) => g.totals.unapplied !== 0n));
  const multi = groups.length > 1 || (groups.length === 1 && groups[0].currency !== company?.BaseCurrency);
  const title = t(`report.title.${kind}_aging` as TKey);
  const partyLabel = t(kind === 'ar' ? 'aging.customer' : 'aging.vendor');
  const listPath = `/c/${companyID}/${kind}`;

  function toggle(id: string) {
    setOpen((s) => {
      const n = new Set(s);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });
  }

  usePageTitle(title, company?.Name);

  /** The report for printing and export; all: also the documents not shown on screen. */
  function build(all: boolean): ReportFile {
    const rows: SheetRow[] = [];
    const money = (u: bigint) => ({ money: u });
    for (const g of groups) {
      for (const r of g.rows) {
        rows.push({ bold: all || open.has(rowId(g.currency, r.id)), cells: [r.party, '', '', g.currency, ...cols.map((b) => money(r.buckets[b])), money(r.total)] });
        if (!all && !open.has(rowId(g.currency, r.id))) continue;
        for (const d of r.docs) {
          rows.push({ indent: 1, cells: [r.party, d.no, d.due ? { date: d.due } : '', g.currency, ...cols.map((b) => (b === d.bucket ? money(d.units) : '')), money(d.units)] });
        }
      }
      rows.push({ bold: true, total: true, shade: true, cells: [t('aging.total'), '', '', g.currency, ...cols.map((b) => money(g.totals[b])), money(g.total)] });
    }
    const name = company?.Name ?? 'Citus';
    return { name: `${name}-${title}-${today}`, sheet: {
      heading: [name, title, t('report.asOfText').replace('{d}', today)],
      columns: [partyLabel, t('aging.doc'), t('aging.due'), t('aging.currency'), ...cols.map((b) => t(`aging.${b}` as TKey)), t('aging.total')],
      rows,
    } };
  }

  const amt = (u: bigint) => (u === 0n ? '' : fmtUnits(u));

  return (
    <>
      <ActionError text={error} className="no-print" />
      <section className="card report-sheet">
        <div className="stmt-toolbar no-print">
          <Link className="ghost" to={listPath}>{t(kind === 'ar' ? 'aging.openList.ar' : 'aging.openList.ap')} »</Link>
          {kind === 'ar' && <Link className="ghost" to={`${listPath}/statements?type=open&period=today`}>{t('nav.statements')} »</Link>}
          <div className="grow" />
          {allIds.length > 0 && (
            <>
              <IconButton icon={ChevronsUpDown} label={t('report.expandAll')} onClick={() => setOpen(new Set(allIds))} />
              <IconButton icon={ChevronsDownUp} label={t('report.collapseAll')} onClick={() => setOpen(new Set())} />
            </>
          )}
          <IconButton icon={RefreshCw} label={t('report.refresh')} loading={loading} onClick={() => setTick((n) => n + 1)} />
          <ReportActions disabled={!groups.length} build={build} />
        </div>

        <header className="stmt-header">
          <div className="stmt-company">{company?.Name}</div>
          <div className="stmt-title">{title}</div>
          <div className="stmt-period">{t('report.asOfText').replace('{d}', today)}</div>
        </header>

        {loading && !docs && <p className="muted">{t('common.loading')}</p>}
        {docs && groups.length === 0 && <p className="muted aging-empty">{t(kind === 'ar' ? 'aging.empty.ar' : 'aging.empty.ap')}</p>}

        {groups.length > 0 && (
          <table className={`stmt aging${loading ? ' stale' : ''}`}>
            <thead>
              <tr>
                <th>{partyLabel}</th>
                {cols.map((b) => (
                  <th key={b} className="num">{t(`aging.${b}` as TKey)}</th>
                ))}
                <th className="num">{t('aging.total')}</th>
              </tr>
            </thead>
            {groups.map((g) => (
              <tbody key={g.currency}>
                {multi && (
                  <tr className="stmt-section depth-0">
                    <td colSpan={cols.length + 2}>{g.currency}</td>
                  </tr>
                )}
                {g.rows.map((r) => {
                  const id = rowId(g.currency, r.id);
                  const shown = open.has(id);
                  return (
                    <Fragment key={id}>
                      <tr className="stmt-account">
                        <td>
                          <button className="stmt-caret" onClick={() => toggle(id)} aria-expanded={shown}
                            aria-label={`${r.party} · ${r.docs.length}`}>
                            {shown ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                          </button>
                          <button className="link stmt-drill" onClick={() => toggle(id)}>{r.party}</button>
                          <span className="muted small aging-count"> · {r.docs.length}</span>
                        </td>
                        {cols.map((b) => (
                          <td key={b} className={`num${b !== 'current' && b !== 'unapplied' && r.buckets[b] > 0n ? ' aging-late' : ''}`}>{amt(r.buckets[b])}</td>
                        ))}
                        <td className="num aging-total">{fmtUnits(r.total)}</td>
                      </tr>
                      {shown && r.docs.map((d) => (
                        <tr key={d.id} className="aging-doc">
                          <td>
                            <span className="aging-doc-no">{d.no}</span>
                            <span className="muted small">
                              {' '}· {d.kind === 'doc'
                                ? d.due ? `${t('aging.due')} ${d.due}` : `${t('aging.noDue')} · ${d.date}`
                                : `${t(`aging.kind.${d.kind}` as TKey)} · ${d.date}`}
                              {d.daysPastDue > 0 && ` · ${t('aging.daysPast').replace('{n}', String(d.daysPastDue))}`}
                            </span>
                          </td>
                          {cols.map((b) => (
                            <td key={b} className="num">{b === d.bucket ? fmtUnits(d.units) : ''}</td>
                          ))}
                          <td className="num">{fmtUnits(d.units)}</td>
                        </tr>
                      ))}
                    </Fragment>
                  );
                })}
                <tr className="stmt-summary depth-0">
                  <td>{t('aging.total')}{multi ? ` · ${g.currency}` : ''}</td>
                  {cols.map((b) => (
                    <td key={b} className="num">{fmtUnits(g.totals[b])}</td>
                  ))}
                  <td className="num">{fmtUnits(g.total)}</td>
                </tr>
              </tbody>
            ))}
          </table>
        )}
        {groups.length > 0 && <p className="muted small no-print">{t('aging.hint')}</p>}
      </section>
    </>
  );
}
