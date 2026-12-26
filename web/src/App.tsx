import { lazy, Suspense, useEffect, useState } from 'react';
import { Routes, Route, Navigate, useParams } from 'react-router-dom';
import { me, myCompanies, needsSetup, RequestError } from './lib/api';
import { LanguageProvider, useLang } from './lib/i18n';
import { LeaveGuardHost } from './lib/leaveGuard';
import { announceSession, UserEmail } from './lib/session';
import { ErrorState, Loading, ToastHost, ConfirmHost } from './ui';
import type { Company } from './lib/types';
import AppShell from './components/AppShell';
import ReloginHost from './components/ReloginHost';
import LoginPage from './pages/LoginPage';
import SetupPage from './pages/SetupPage';
import CompanyPage from './pages/CompanyPage';
import DashboardPage from './pages/DashboardPage';
import JournalPage from './pages/JournalPage';
import JournalEntryPage from './pages/JournalEntryPage';
import JournalDetailPage from './pages/JournalDetailPage';
import DocListPage from './pages/DocListPage';
import DocFormPage from './pages/DocFormPage';
import DocPaymentPage from './pages/DocPaymentPage';
import DocDetailPage from './pages/DocDetailPage';
import AdminPage from './pages/AdminPage';
import PartyListPage from './pages/PartyListPage';
import PartyNewPage from './pages/PartyNewPage';
import PartyPage from './pages/PartyPage';
import StatementsPage from './pages/StatementsPage';
import BankPage from './pages/BankPage';
import BankTransferPage from './pages/BankTransferPage';
import ChartAccountPage from './pages/ChartAccountPage';
import ReportsPage from './pages/ReportsPage';
import PeriodsPage from './pages/PeriodsPage';
import MembersPage from './pages/MembersPage';
import ProfilePage from './pages/ProfilePage';
import ChequeDetailPage from './pages/ChequeDetailPage';
import ChequeFormPage from './pages/ChequeFormPage';
import ChequePrintPage from './pages/ChequePrintPage';
import AIPage from './pages/AIPage';
import IntakePage from './pages/IntakePage';
import IntakeDocPage from './pages/IntakeDocPage';
import MerchantsPage from './pages/MerchantsPage';
import ChequesPage from './pages/ChequesPage';
import NumberCheckPage from './pages/NumberCheckPage';
import NumberingPage from './pages/NumberingPage';
import HomePage from './pages/HomePage';
import ReconcilePage from './pages/ReconcilePage';
import PayrollPage from './pages/PayrollPage';
import TaxPage from './pages/TaxPage';
import RatesPage from './pages/RatesPage';
import RevaluationPage from './pages/RevaluationPage';

const IS_DEV = (import.meta as ImportMeta & { env: { DEV: boolean } }).env.DEV;
const UiShowcasePage = IS_DEV
  ? lazy(() => import('./pages/UiShowcasePage'))
  : null;

/** A company's pages. Another company starts them afresh, so nothing of the last one stays on screen. */
function CompanyRoute(props: { isSysadmin: boolean; children: React.ReactNode }) {
  const { companyID } = useParams();
  return <CompanyShell key={companyID} {...props} />;
}

function CompanyShell({
  isSysadmin,
  children,
}: {
  isSysadmin: boolean;
  children: React.ReactNode;
}) {
  const [company, setCompany] = useState<Company | null>(null);
  const [failed, setFailed] = useState('');
  const { t, offerLang } = useLang();

  function load() {
    setFailed('');
    myCompanies()
      .then((r) => {
        // companyID is in the URL; find the matching company.
        const id = window.location.pathname.split('/')[2];
        const c = (r.companies ?? []).find((x) => x.ID === id);
        if (c) {
          setCompany(c);
          offerLang(c.Language);
        }
      })
      .catch((e) => setFailed(e instanceof Error ? e.message : String(e)));
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(load, []);

  return (
    <AppShell company={company ?? undefined} isSysadmin={isSysadmin}>
      {failed && (
        <div className="error load-problem" role="alert">
          {t('app.companyDown')} {failed} <button type="button" className="ghost" onClick={load}>{t('ui.action.retry')}</button>
        </div>
      )}
      {children}
    </AppShell>
  );
}

function AppRoutes({ userId, isSysadmin }: { userId: string; isSysadmin: boolean }) {
  return (
    <Routes>
      <Route
        path="/"
        element={
          <AppShell isSysadmin={isSysadmin}>
            <HomePage isSysadmin={isSysadmin} />
          </AppShell>
        }
      />
      <Route
        path="/companies"
        element={
          <AppShell isSysadmin={isSysadmin}>
            <CompanyPage isSysadmin={isSysadmin} />
          </AppShell>
        }
      />
      <Route
        path="/c/:companyID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DashboardPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocListPage key="ar" mod="ar" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/statements"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <StatementsPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/invoices/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocFormPage key="ar-docs" mod="ar" kind="docs" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/credits/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocFormPage key="ar-credits" mod="ar" kind="credits" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/receipts/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocPaymentPage key="ar" mod="ar" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/invoices/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ar-docs" mod="ar" kind="docs" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/receipts/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ar-payments" mod="ar" kind="payments" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ar/credits/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ar-credits" mod="ar" kind="credits" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocListPage key="ap" mod="ap" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/bills/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocFormPage key="ap-docs" mod="ap" kind="docs" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/credits/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocFormPage key="ap-credits" mod="ap" kind="credits" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/payments/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocPaymentPage key="ap" mod="ap" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/bills/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ap-docs" mod="ap" kind="docs" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/payments/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ap-payments" mod="ap" kind="payments" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ap/credits/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <DocDetailPage key="ap-credits" mod="ap" kind="credits" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/entries"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <JournalPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/entries/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <JournalEntryPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/entries/:entryID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <JournalDetailPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/members"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <MembersPage userId={userId} />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/profile"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ProfilePage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/cheques"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ChequesPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/cheques/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ChequeFormPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/cheques/print"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ChequePrintPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/cheques/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ChequeDetailPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/numbering"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <NumberingPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/numbering/check"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <NumberCheckPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/customers"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyListPage key="ar" mod="ar" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/customers/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyNewPage key="ar" mod="ar" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/customers/:partyID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyPage key="ar" mod="ar" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/vendors"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyListPage key="ap" mod="ap" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/vendors/new"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyNewPage key="ap" mod="ap" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/vendors/:partyID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PartyPage key="ap" mod="ap" />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/bank"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <BankPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/bank/transfer"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <BankTransferPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/reconcile"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ReconcilePage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/payroll"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PayrollPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/chart"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ChartAccountPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/reports"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <ReportsPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/periods"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <PeriodsPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/tax"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <TaxPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/rates"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <RatesPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/ai"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <AIPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/intake"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <IntakePage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/intake/merchants"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <MerchantsPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/intake/:docID"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <IntakeDocPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/c/:companyID/revaluation"
        element={
          <CompanyRoute isSysadmin={isSysadmin}>
            <RevaluationPage />
          </CompanyRoute>
        }
      />
      <Route
        path="/admin"
        element={
          isSysadmin ? (
            <AppShell isSysadmin={isSysadmin}>
              <AdminPage userId={userId} />
            </AppShell>
          ) : (
            <Navigate to="/companies" replace />
          )
        }
      />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}

export default function App() {
  const [userId, setUserId] = useState<string | null>(null);
  const [email, setEmail] = useState('');
  const [isSysadmin, setIsSysadmin] = useState(false);
  const [needsFirstRun, setNeedsFirstRun] = useState(false);
  const [loading, setLoading] = useState(true);
  const [down, setDown] = useState('');

  // Only "no session" leads to the login page. A server that does not answer
  // is not a reason to log in again.
  async function start() {
    try {
      const u = await me().catch((e) => {
        if (e instanceof RequestError && e.status === 401) return null;
        throw e;
      });
      announceSession(u?.user_id ?? '');
      if (u) {
        setUserId(u.user_id);
        setEmail(u.email);
        setIsSysadmin(!!u.is_sysadmin);
      } else {
        setNeedsFirstRun((await needsSetup()).needs_setup);
      }
      setDown('');
    } catch (e) {
      setDown(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => { start(); }, []);

  async function handleLogin() {
    const u = await me();
    announceSession(u.user_id);
    setUserId(u.user_id);
    setEmail(u.email);
    setIsSysadmin(!!u.is_sysadmin);
    setNeedsFirstRun(false);
  }

  // The showcase is a development-only tool and deliberately avoids the login
  // and company shell so component states can be inspected in isolation.
  if (IS_DEV && UiShowcasePage && window.location.pathname === '/__ui') {
    return (
      <LanguageProvider>
        <Routes>
          <Route
            path="/__ui"
            element={
              <Suspense fallback={<Loading variant="center" />}>
                <UiShowcasePage />
              </Suspense>
            }
          />
        </Routes>
        <ToastHost />
        <ConfirmHost />
      </LanguageProvider>
    );
  }

  if (loading) {
    return <LanguageProvider><LoadingScreen /></LanguageProvider>;
  }

  if (down) {
    return <LanguageProvider><DownScreen message={down} onRetry={start} /></LanguageProvider>;
  }

  if (!userId && needsFirstRun) {
    return (
      <LanguageProvider>
        <SetupPage onDone={handleLogin} />
        <ToastHost />
        <ConfirmHost />
      </LanguageProvider>
    );
  }

  if (!userId) {
    return (
      <LanguageProvider>
        <LoginPage onLogin={handleLogin} />
        <ToastHost />
        <ConfirmHost />
      </LanguageProvider>
    );
  }

  return (
    <LanguageProvider>
      <UserEmail.Provider value={email}>
        <AppRoutes userId={userId} isSysadmin={isSysadmin} />
      </UserEmail.Provider>
      <LeaveGuardHost />
      <ReloginHost userId={userId} />
      <ToastHost />
      <ConfirmHost />
    </LanguageProvider>
  );
}

/** The server did not say who is logged in. */
function DownScreen({ message, onRetry }: { message: string; onRetry: () => Promise<void> }) {
  const { t } = useLang();
  const [busy, setBusy] = useState(false);
  return (
    <div className="login-wrap">
      <div className="card login-card">
        <h1>{t('app.down')}</h1>
        <ErrorState message={message} retrying={busy} onRetry={async () => { setBusy(true); await onRetry(); setBusy(false); }} />
      </div>
    </div>
  );
}

/** The loading placeholder, in the saved UI language. */
function LoadingScreen() {
  const { t } = useLang();
  return <div className="center">{t('common.loading')}</div>;
}
