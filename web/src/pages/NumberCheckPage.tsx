import { Fragment, useEffect, useState, type ReactNode } from 'react';
import { Link, useParams } from 'react-router-dom';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { checkNumbers, type NumberCheck, type NumberSeries } from '../lib/numbering';
import ActionError from '../components/ActionError';

/** Where a document of a kind opens; the others have no page of their own. */
const PAGE: Record<string, string> = {
  'ar.invoice': 'ar/invoices', 'ar.receipt': 'ar/receipts', 'ar.credit': 'ar/credits',
  'ap.bill': 'ap/bills', 'ap.payment': 'ap/payments', 'ap.vcredit': 'ap/credits',
};
/** How many numbers a cell lists. */
const SHOWN = 8;

/** Numbers missing, numbers void and vendor invoices entered twice, over all documents. */
export default function NumberCheckPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [data, setData] = useState<NumberCheck | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    checkNumbers(companyID).then((d) => live && setData(d))
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  const label = (s: NumberSeries) => (s.kind === 'cheque' ? `${t('nav.cheques')} · ${s.account}` : t(`numbering.${s.kind}` as TKey));
  const missing = (data?.series ?? []).reduce((n, s) => n + s.missing, 0);
  const dups = data?.duplicates ?? [];

  /** The first few of a list, and how many there are in all. */
  const some = <T,>(list: T[], total: number, show: (x: T) => ReactNode) => (
    <>
      {list.slice(0, SHOWN).map((x, i) => <Fragment key={i}>{i > 0 && t('numbering.sep')}{show(x)}</Fragment>)}
      {list.length > SHOWN && <span className="muted"> {t('numcheck.more').replace('{n}', String(total))}</span>}
    </>
  );
  const doc = (kind: string) => (d: { id: string; number: string }) =>
    (PAGE[kind] ? <Link to={`/c/${companyID}/${PAGE[kind]}/${d.id}`}>{d.number}</Link> : d.number);

  return (
    <div className="page">
      <main className="content numcheck-page">
        <div className="ops-head">
          <h2>{t('numcheck.title')}</h2>
          <Link className="pill" to={`/c/${companyID}/numbering`}>« {t('nav.numbering')}</Link>
        </div>
        <ActionError text={error} />
        {!data && !error && <p className="muted">{t('common.loading')}</p>}
        {data && (
          <>
            <section className="card list-card">
              <p className="numcheck-result"><b className={missing + dups.length > 0 ? 'missing' : ''}>
                {data.series.length === 0 ? t('numcheck.none') : missing + dups.length === 0 ? t('numcheck.clean')
                  : t('numcheck.found').replace('{m}', String(missing)).replace('{d}', String(dups.length))}</b></p>
              <p className="muted small">{t('numcheck.intro')}</p>
              {data.series.length > 0 && (
                <table className="report">
                  <thead>
                    <tr>
                      <th>{t('numbering.doc')}</th>
                      <th>{t('numcheck.range')}</th>
                      <th className="num">{t('numcheck.count')}</th>
                      <th>{t('numcheck.void')}</th>
                      <th>{t('numcheck.missing')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.series.map((s) => (
                      <tr key={`${s.kind}|${s.account ?? ''}|${s.lead}`}>
                        <td>{label(s)}</td>
                        <td className="list">
                          {s.first}{s.last !== s.first && ` – ${s.last}`}
                          {s.ahead_count > 0 && <div className="muted small">{t('numcheck.ahead')}{some(s.ahead, s.ahead_count, doc(s.kind))}</div>}
                        </td>
                        <td className="num">{s.count}</td>
                        <td className="list">{s.void_count > 0 ? some(s.voids, s.void_count, doc(s.kind)) : '—'}</td>
                        <td className="list">
                          {s.missing === 0 ? '—' : (
                            <span className="missing">{some(s.gaps, s.missing, (g) => (g.count === 1 ? g.from
                              : `${g.from} – ${g.to}${t('numcheck.nos').replace('{n}', String(g.count))}`))}</span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
              {data.series.some((s) => s.kind === 'cheque' && s.missing > 0) && (
                <p className="muted small">{t('numcheck.chequeHint')} <Link to={`/c/${companyID}/cheques`}>{t('numbering.chequeLink')}</Link></p>
              )}
            </section>
            {dups.length > 0 && (
              <section className="card list-card">
                <h2>{t('numcheck.dups')}</h2>
                <p className="muted small">{t('numcheck.dupsHint')}</p>
                <table className="report">
                  <thead>
                    <tr>
                      <th>{t('nav.vendors')}</th>
                      <th>{t('numcheck.ref')}</th>
                      <th>{t('numcheck.bills')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {dups.map((d) => (
                      <tr key={d.bills[0].id}>
                        <td>{d.vendor}</td>
                        <td className="list">{d.reference}</td>
                        <td>
                          {d.bills.map((b) => (
                            <div key={b.id}>
                              <Link to={`/c/${companyID}/ap/bills/${b.id}`}>{b.number}</Link>
                              {' '}<span className="muted">{b.date}</span> {fmtUnits(toUnits(b.total))} {b.currency}
                            </div>
                          ))}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}
          </>
        )}
      </main>
    </div>
  );
}
