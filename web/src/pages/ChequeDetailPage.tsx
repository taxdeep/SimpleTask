import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, Ban, Copy, Printer } from 'lucide-react';
import { voidBankTransaction } from '../lib/api';
import { getCheque, getChequeEntries, printPath, type WrittenCheque } from '../lib/cheques';
import type { DocEntry } from '../lib/docs';
import { useLatest } from '../lib/latest';
import { useLang } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { useCompany } from '../lib/useCompany';
import DocEntries from '../components/DocEntries';
import { Badge, confirm, toast } from '../ui';
import ActionError from '../components/ActionError';

const amt = (s?: string) => fmtUnits(toUnits(s));

/** One cheque written on the bank side: what it paid for, its journal entries. */
export default function ChequeDetailPage() {
  const { companyID = '', docID = '' } = useParams();
  const { t } = useLang();
  const { company } = useCompany(companyID);
  const [c, setC] = useState<WrittenCheque | null>(null);
  const [entries, setEntries] = useState<DocEntry[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const latest = useLatest();
  const load = useCallback(async () => {
    const live = latest();
    try {
      const [doc, gl] = await Promise.all([getCheque(companyID, docID), getChequeEntries(companyID, docID)]);
      if (!live()) return;
      setC(doc);
      setEntries(gl);
      setError('');
    } catch (e) {
      if (live()) setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, docID]);
  useEffect(() => {
    setC(null);
    load();
  }, [load]);

  const title = `${t('chq.one')} ${c?.number ?? ''}`.trim();
  usePageTitle(title, company?.Name);

  async function doVoid() {
    if (!c || !(await confirm({
      title: t('chq.voidTitle').replace('{no}', c.number), body: t('chq.voidBody'), confirmLabel: t('bank.voidAction'), danger: true,
    }))) return;
    setBusy(true);
    try {
      await voidBankTransaction(companyID, c.id);
      toast.success(t('chq.voided').replace('{no}', c.number));
      await load();
    } catch (e) {
      await load(); // it may be void all the same
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  const isVoid = c?.status === 'void';
  const canPost = !!company && company.Role !== 'viewer';
  const base = `/c/${companyID}/cheques`;
  return (
    <div className="page">
      <main className="content je-page ar-doc">
        <header className="page-head">
          <Link className="ghost back-link" to={`${base}${c ? `?account=${encodeURIComponent(c.account_code)}` : ''}`}><ArrowLeft size={14} /> {t('nav.cheques')}</Link>
          <div className="grow" />
          {c && canPost && !isVoid && <button className="ghost act danger" disabled={busy} onClick={doVoid}><Ban size={14} /> {t('bank.voidAction')}</button>}
          {c && canPost && <Link className="ghost act" to={`${base}/new?copy=${c.id}`}><Copy size={14} /> {t('chq.copy')}</Link>}
          {c && !isVoid && <Link className="btn-primary-link" to={printPath(companyID, 'bank', c.id)}><Printer size={14} /> {t('chq.print')}</Link>}
        </header>
        <ActionError text={error} />
        {!c && !error && <p className="muted">{t('common.loading')}</p>}
        {c && (
          <section className="card je-sheet">
            <header className="je-title">
              <div>
                <h1>
                  {title}{' '}
                  <Badge tone={isVoid ? 'neutral' : c.cleared ? 'success' : 'info'}>
                    {t(isVoid ? 'cheque.void' : c.cleared ? 'cheque.cleared' : 'cheque.issued')}
                  </Badge>
                </h1>
                <p className="je-memo">{c.payee}</p>
              </div>
              <dl className="je-facts">
                <div><dt>{t('doc.date')}</dt><dd>{c.date}</dd></div>
                <div><dt>{t('cheque.account')}</dt><dd>{c.account_code} · {c.account_name}</dd></div>
                <div><dt>{t('chq.bankNo')}</dt><dd>{c.doc_no}</dd></div>
                {c.exchange_rate && company && c.currency !== company.BaseCurrency && (
                  <div><dt>{t('ledger.rate')}</dt><dd>1 {c.currency} = {c.exchange_rate} {company.BaseCurrency}</dd></div>
                )}
              </dl>
            </header>
            <table className="stmt">
              <thead>
                <tr><th>{t('ledger.account')}</th><th>{t('ar.desc')}</th><th>{t('doc.tax')}</th><th className="num">{t(c.tax_included && c.lines.some((l) => l.tax_code) ? 'chq.amountIn' : 'doc.amount')}</th></tr>
              </thead>
              <tbody>
                {c.lines.map((l, i) => (
                  <tr key={i}>
                    <td>{l.account_code} · {l.account_name}</td><td>{l.description}</td><td>{l.tax_code || '—'}</td><td className="num">{amt(l.amount)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div className="doc-tax">
              {c.subtotal && <div className="doc-tax-row"><span className="lbl">{t('doc.subtotal')}</span><span className="amt">{amt(c.subtotal)}</span></div>}
              {c.taxes.map((x) => (
                <div className="doc-tax-row" key={x.code}>
                  <span className="lbl">{x.code}{toUnits(x.recoverable) !== 0n && <span className="muted small"> · {t('doc.recoverable')} {amt(x.recoverable)}</span>}</span>
                  <span className="amt">{amt(x.amount)}</span>
                </div>
              ))}
              <div className="doc-tax-row total"><span className="lbl">{t('doc.total')}</span><b className="amt">{amt(c.total)} {c.currency}</b></div>
            </div>
            {c.memo && <p className="ar-memo"><span className="muted">{t('ar.memo')}: </span>{c.memo}</p>}
            {c.created_by_name && <p className="muted small">{t('ar.createdBy').replace('{who}', c.created_by_name)}</p>}
          </section>
        )}
        {c && <DocEntries companyID={companyID} entries={entries} base={company && c.currency !== company.BaseCurrency ? company.BaseCurrency : undefined} />}
      </main>
    </div>
  );
}
