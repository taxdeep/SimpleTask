import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import PartyForm from '../components/party/PartyForm';
import type { Mod } from '../lib/docs';
import { useLang } from '../lib/i18n';
import { usePageTitle } from '../lib/pageTitle';
import { PARTY_KIND, partyPath } from '../lib/parties';
import { useCompany } from '../lib/useCompany';

export default function PartyNewPage({ mod }: { mod: Mod }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const navigate = useNavigate();
  const { company } = useCompany(companyID);
  const title = t(`party.new.${PARTY_KIND[mod]}`);
  usePageTitle(title, company?.Name);
  const list = partyPath(companyID, mod);
  return (
    <div className="page">
      <main className="content pty-page">
        <header className="page-head">
          <Link className="ghost back-link" to={list}><ArrowLeft size={14} /> {t(mod === 'ar' ? 'nav.customers' : 'nav.vendors')}</Link>
          <h1>{title}</h1>
        </header>
        <PartyForm companyID={companyID} mod={mod} readOnly={company?.Role === 'viewer'} onCancel={() => navigate(list)}
          onSaved={(p) => navigate(partyPath(companyID, mod, p.id), { replace: true })} />
      </main>
    </div>
  );
}
