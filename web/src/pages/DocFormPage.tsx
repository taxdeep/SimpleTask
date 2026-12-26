import { useEffect, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import DocForm, { type DocFormKind } from '../components/DocForm';
import { getDoc, useDocText, type Doc, type Mod } from '../lib/docs';
import { useLang } from '../lib/i18n';
import { usePageTitle } from '../lib/pageTitle';
import { partyPath } from '../lib/parties';
import { useCompany } from '../lib/useCompany';
import ActionError from '../components/ActionError';

/** New invoice or bill (?copy=<id>), or new credit (?from=<id> credits that document). */
export default function DocFormPage({ mod, kind }: { mod: Mod; kind: DocFormKind }) {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();
  const m = useDocText(mod);
  const source = params.get(kind === 'credits' ? 'from' : 'copy') ?? '';
  /** Opened from a customer's or vendor's page. */
  const party = params.get('party') ?? '';
  const [round, setRound] = useState(0);
  const [doc, setDoc] = useState<Doc | null>(null);
  const [error, setError] = useState('');
  const { company } = useCompany(companyID);
  usePageTitle(m(`new.${kind}`), company?.Name);

  // The invoice to copy or to credit.
  useEffect(() => {
    setDoc(null);
    setError('');
    if (!source) return;
    let live = true;
    getDoc(companyID, mod, 'docs', source)
      .then((d) => live && setDoc(d))
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, source]);

  const list = party ? partyPath(companyID, mod, party) : `/c/${companyID}/${mod}${kind === 'credits' ? '?tab=credits' : ''}`;
  const from = source && round === 0 ? doc : null;
  return (
    <div className="page">
      <main className="content je-page ar-form">
        <header className="page-head">
          <Link className="ghost back-link" to={list}><ArrowLeft size={14} /> {party ? t(mod === 'ar' ? 'party.customer' : 'party.vendor') : m('back')}</Link>
          <h1>{m(`new.${kind}`)}</h1>
        </header>
        <ActionError text={error} />
        {source && round === 0 && !doc
          ? !error && <p className="muted">{t('common.loading')}</p>
          : <DocForm key={`${kind}|${source}|${round}`} mod={mod} kind={kind} companyID={companyID} from={from} party={party} list={list}
            onAnother={kind === 'credits' && from ? undefined : () => setRound((n) => n + 1)} />}
      </main>
    </div>
  );
}
