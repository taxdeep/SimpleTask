import { Link, useNavigate } from 'react-router-dom';
import { COLL, useDocText, type Mod } from '../../lib/docs';
import { todayStr } from '../../lib/fiscalYear';
import { useLang } from '../../lib/i18n';
import type { PartyDoc } from '../../lib/partyActivity';
import { fmtUnits, toUnits } from '../../lib/money';
import { Checkbox } from '../../ui';
import EmptyRow from '../EmptyRow';

/** What is not settled: open invoices or bills, the first due first, then payments and credits not applied yet. */
export default function PartyOpen({ companyID, mod, party, rows, late, onLate, base, canPost }: {
  companyID: string;
  mod: Mod;
  party: string;
  /** Null: still loading. */
  rows: PartyDoc[] | null;
  /** Only what is overdue. */
  late: boolean;
  onLate: (on: boolean) => void;
  base: string;
  canPost: boolean;
}) {
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const today = todayStr();
  const overdue = (r: PartyDoc) => r.kind === 'docs' && !!r.due_date && r.due_date < today;
  const shown = (rows ?? []).filter((r) => !late || overdue(r));
  const signed = (r: PartyDoc, v: string) => (r.kind === 'docs' ? toUnits(v) : -toUnits(v));
  const money = (u: bigint, c: string) => `${fmtUnits(u)}${c !== base ? ` ${c}` : ''}`;
  const sums: Record<string, bigint> = {};
  for (const r of shown) sums[r.currency] = (sums[r.currency] ?? 0n) + signed(r, r.left);
  const pay = `/c/${companyID}/${mod}/${COLL[mod].payments}/new`;
  return (
    <section className="card ar-list">
      <div className="pty-tools">
        <Checkbox checked={late} onChange={onLate} label={t('party.lateOnly')} />
        <span className="grow" />
        {canPost && <Link className="ghost act" to={`${pay}?party=${party}`}>{m('new.payments')}</Link>}
      </div>
      <table className="report journal">
        <thead>
          <tr>
            <th>{t('party.type')}</th><th>{t('party.docNo')}</th><th>{t('doc.date')}</th><th>{t('doc.due')}</th><th>{t('party.refMemo')}</th>
            <th className="num">{m('total')}</th><th className="num">{t('party.balance')}</th><th />
          </tr>
        </thead>
        <tbody>
          {shown.length === 0 && <EmptyRow cols={8} loading={!rows} onClear={late ? () => onLate(false) : undefined} title={t(late ? 'party.noLate' : 'party.noOpen')} />}
          {shown.map((r) => {
            const to = `/c/${companyID}/${mod}/${COLL[mod][r.kind]}/${r.id}`;
            const days = overdue(r) ? Math.round((Date.parse(today) - Date.parse(r.due_date)) / 86400000) : 0;
            return (
              <tr key={r.id} className="clickable" onClick={() => navigate(to)}>
                <td className="nowrap">{m(`one.${r.kind}`)}</td>
                <td className="nowrap"><Link to={to} onClick={(e) => e.stopPropagation()}>{r.no}</Link></td>
                <td className="nowrap">{r.date}</td>
                <td className="nowrap">{r.due_date}{days > 0 && <span className="ar-late"> · {m('daysLate').replace('{n}', String(days))}</span>}</td>
                <td>{[r.reference, r.memo].filter(Boolean).join(' · ')}</td>
                <td className="num nowrap">{money(signed(r, r.total), r.currency)}</td>
                <td className="num nowrap"><b>{money(signed(r, r.left), r.currency)}</b></td>
                <td className="num nowrap">
                  {canPost && r.kind === 'docs' && <Link to={`${pay}?doc=${r.id}`} onClick={(e) => e.stopPropagation()}>{m('pay')}</Link>}
                </td>
              </tr>
            );
          })}
        </tbody>
        {shown.length > 0 && (
          <tfoot>
            {Object.keys(sums).sort().map((c) => (
              <tr key={c} className="report-total"><td colSpan={6}>{t('common.total')} ({c})</td><td className="num">{fmtUnits(sums[c])}</td><td /></tr>
            ))}
          </tfoot>
        )}
      </table>
    </section>
  );
}
