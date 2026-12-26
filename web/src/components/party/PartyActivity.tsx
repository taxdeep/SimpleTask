import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { COLL, KINDS, newPath, useDocText, type DocKind, type DocRow, type Mod } from '../../lib/docs';
import { useLang } from '../../lib/i18n';
import { runningBalance, type PartyDoc } from '../../lib/partyActivity';
import { fmtUnits, toUnits } from '../../lib/money';
import type { UrlText } from '../../lib/useUrlText';
import { AllocStatusBadge, DocStatusBadge, SearchBox, Segmented } from '../../ui';
import EmptyRow from '../EmptyRow';

/** Every document, payment and credit of a party, the latest first, with the balance after each. */
export default function PartyActivity({ companyID, mod, party, rows, more, kind, onKind, box, base, canPost }: {
  companyID: string;
  mod: Mod;
  party: string;
  /** Null: still loading. */
  rows: PartyDoc[] | null;
  /** There are older ones that were not read. */
  more: boolean;
  /** Only this kind; '' shows all. */
  kind: DocKind | '';
  onKind: (k: DocKind | '') => void;
  box: UrlText;
  base: string;
  canPost: boolean;
}) {
  const { t } = useLang();
  const m = useDocText(mod);
  const navigate = useNavigate();
  const after = useMemo(() => runningBalance(rows ?? []), [rows]);
  const q = box.text.trim().toLowerCase();
  const plain = q.replace(/,/g, '');
  const hit = (r: DocRow) => [r.no, r.reference, r.memo, r.date].some((x) => x.toLowerCase().includes(q)) || (!!plain && fmtUnits(toUnits(r.total)).replace(/,/g, '').includes(plain));
  const shown = (rows ?? []).filter((r) => (!kind || r.kind === kind) && (!q || hit(r)));
  // Older ones missing: what the balance was is not known.
  const running = !kind && !q && !more;
  const money = (u: bigint, c: string) => `${fmtUnits(u)}${c !== base ? ` ${c}` : ''}`;
  const all = `/c/${companyID}/${mod}?party=${party}`;
  return (
    <section className="card ar-list">
      <div className="pty-tools">
        <Segmented value={kind} onChange={(v) => onKind(v as DocKind | '')} ariaLabel={t('party.type')}
          options={[{ value: '', label: t('party.st.all') }, ...KINDS.map((k) => ({ value: k, label: m(`tab.${k}`) }))]} />
        <SearchBox box={box} placeholder={t('party.activityPh')} shown={shown.length} total={rows?.length} />
      </div>
      <table className="report journal">
        <thead>
          <tr>
            <th>{t('doc.date')}</th><th>{t('party.type')}</th><th>{t('party.docNo')}</th><th>{t('party.refMemo')}</th><th>{t('doc.status')}</th>
            <th className="num">{t('ledger.debit')}</th><th className="num">{t('ledger.credit')}</th>
            {running && <th className="num">{t('party.balance')}</th>}
          </tr>
        </thead>
        <tbody>
          {shown.length === 0 && (
            <EmptyRow cols={7 + Number(running)} loading={!rows} onClear={kind || q ? () => { box.set(''); onKind(''); } : undefined} title={t('party.noActivity')}
              action={canPost ? { label: m('new.docs'), onClick: () => navigate(`${newPath(companyID, mod, 'docs')}&party=${party}`) } : undefined} />
          )}
          {shown.map((r) => {
            const to = `/c/${companyID}/${mod}/${COLL[mod][r.kind]}/${r.id}`;
            // Receivable: an invoice is a debit. Payable: a bill is a credit.
            const debit = (r.kind === 'docs') === (mod === 'ar');
            const amount = money(toUnits(r.total), r.currency);
            return (
              <tr key={r.id} className={`clickable${r.status === 'void' ? ' muted' : ''}`} onClick={() => navigate(to)}>
                <td className="nowrap">{r.date}</td>
                <td className="nowrap">{m(`one.${r.kind}`)}</td>
                <td className="nowrap"><Link to={to} onClick={(e) => e.stopPropagation()}>{r.no}</Link></td>
                <td>{[r.reference, r.memo].filter(Boolean).join(' · ')}</td>
                <td className="nowrap">
                  {r.kind === 'docs' ? <DocStatusBadge status={r.status} /> : <AllocStatusBadge status={r.status} amount={r.total} unallocated={r.left} />}
                </td>
                <td className="num nowrap">{debit && amount}</td>
                <td className="num nowrap">{!debit && amount}</td>
                {running && <td className="num nowrap"><b>{r.status === 'void' ? '' : money(after.get(r.id) ?? 0n, r.currency)}</b></td>}
              </tr>
            );
          })}
        </tbody>
      </table>
      {more && <p className="muted small">{t('party.older')} <Link to={all}>{t('party.seeAll')}</Link></p>}
    </section>
  );
}
