import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { useLang } from '../lib/i18n';
import { getIntake, retryIntake, type DocKind } from '../lib/intake';
import { MessageBar } from '../ui';
import IntakeBillPage from './IntakeBillPage';
import IntakeReviewPage from './IntakeReviewPage';

/** An uploaded file: a statement or a vendor bill, each with its own page. */
export default function IntakeDocPage() {
  const { companyID = '', docID = '' } = useParams();
  const { t } = useLang();
  const [doc, setDoc] = useState<{ id: string; kind: DocKind } | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    setDoc(null);
    setError('');
    getIntake(companyID, docID).then((r) => live && setDoc({ id: r.id, kind: r.kind }))
      .catch((e) => live && setError(e instanceof Error ? e.message : String(e)));
    return () => { live = false; };
  }, [companyID, docID]);

  const readAs = (kind: DocKind) => async () => {
    await retryIntake(companyID, docID, kind);
    setDoc({ id: docID, kind });
  };
  if (doc?.id !== docID) {
    return (
      <div className="page">
        <main className="content ik-review">
          {error && <><MessageBar tone="error" dismissible={false}>{error}</MessageBar><Link to={`/c/${companyID}/intake`} className="back-link"><ArrowLeft size={15} /> {t('intake.title')}</Link></>}
        </main>
      </div>
    );
  }
  return doc.kind === 'bill'
    ? <IntakeBillPage key={docID} onStatement={readAs('statement')} />
    : <IntakeReviewPage onBill={readAs('bill')} />;
}
