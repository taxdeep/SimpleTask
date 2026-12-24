import { Link } from 'react-router-dom';
import type { DocEntry } from '../lib/docs';
import { useLang, type TKey } from '../lib/i18n';
import { entryNo } from '../lib/journal';
import { fmtUnits, toUnits } from '../lib/money';

const side = (s: string) => (toUnits(s) ? fmtUnits(toUnits(s)) : '');

/** The journal entry of a document, and its reversal once voided; base names the currency when it is not the document's. */
export default function DocEntries({ companyID, entries, base }: { companyID: string; entries: DocEntry[]; base?: string }) {
  const { t } = useLang();
  if (entries.length === 0) return null;
  return (
    <section className="card ar-block">
      <h3>{t('ar.entries')}{base && <span className="muted small"> ({base})</span>}</h3>
      {entries.map((e) => (
        <div key={e.entry_id} className="ar-entry">
          <p>
            {t(`ar.entry.${e.kind}` as TKey)} · <Link to={`/c/${companyID}/entries/${e.entry_id}`}>{entryNo(e)}</Link>
            <span className="muted"> · {e.date}</span>
          </p>
          <table className="report">
            <thead><tr><th>{t('ledger.account')}</th><th className="num">{t('ledger.debit')}</th><th className="num">{t('ledger.credit')}</th></tr></thead>
            <tbody>
              {e.lines.map((l, i) => (
                <tr key={i}>
                  <td>{l.account_code} · {l.account_name}</td>
                  <td className="num">{side(l.base_debit)}</td>
                  <td className="num">{side(l.base_credit)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ))}
    </section>
  );
}
