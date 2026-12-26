import { useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { isConflict, myCompanies, updateCompanyProfile, type CompanyProfileInput } from '../lib/api';
import EditConflict from '../components/EditConflict';
import { currencyOptions, normCurrency } from '../lib/currencies';
import { differs, useLeaveGuard } from '../lib/leaveGuard';
import { useLang, type Language } from '../lib/i18n';
import { todayStr } from '../lib/fiscalYear';
import type { Company } from '../lib/types';
import { DatePicker } from '../ui';

/** Currencies offered in the base-currency select. Free-text is still possible
 *  through the backend, but the curated list covers the common cases. */
const BASE_CURRENCIES = currencyOptions.map((o) => o.value);

const MONTH_NAMES_ZH = ['1 月', '2 月', '3 月', '4 月', '5 月', '6 月', '7 月', '8 月', '9 月', '10 月', '11 月', '12 月'];
const MONTH_NAMES_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

// The year in fiscal_year_start is only a seed (see lib/fiscalYear.ts): only
// month + day drive the fiscal calendar. A leap year keeps 29 Feb representable.
const FISCAL_SEED_YEAR = 2000;

/** "YYYY-MM-DD" (or "MM-DD") -> [month, day] as decimal strings. */
function splitFiscalStart(value?: string): [string, string] {
  const m = /^(?:(\d{4})-)?(\d{1,2})-(\d{1,2})/.exec(value ?? '');
  if (!m) return ['1', '1'];
  return [String(Number(m[2])), String(Number(m[3]))];
}

/** [month, day] -> "YYYY-MM-DD" using the fixed seed year. */
function fiscalStartValue(month: string, day: string): string {
  const p = (n: string) => String(Number(n)).padStart(2, '0');
  return `${FISCAL_SEED_YEAR}-${p(month)}-${p(day)}`;
}

function daysInMonth(month: string): number {
  return new Date(FISCAL_SEED_YEAR, Number(month), 0).getDate();
}

/**
 * ProfilePage — company-wide settings: legal details, fiscal year and the
 * currencies the books may transact in. Everything is saved in one PATCH to
 * /api/c/{companyID}/profile (admin/owner only).
 */
export default function ProfilePage() {
  const { companyID = '' } = useParams();
  const { t, lang, offerLang } = useLang();

  const [company, setCompany] = useState<Company | null>(null);
  const [name, setName] = useState('');
  const [address, setAddress] = useState('');
  const [taxID, setTaxID] = useState('');
  const [incorporated, setIncorporated] = useState('');
  const [fiscalMonth, setFiscalMonth] = useState('1');
  const [fiscalDay, setFiscalDay] = useState('1');
  const [baseCurrency, setBaseCurrency] = useState('CAD');
  const [allowed, setAllowed] = useState<string[]>([]);
  const [extraCurrency, setExtraCurrency] = useState('');
  const [language, setLanguage] = useState<Language>('zh');
  /** Somebody else saved the profile. */
  const [conflict, setConflict] = useState(false);

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [canEdit, setCanEdit] = useState(true);

  /** Shows the profile as saved. */
  function show(c: Company) {
    setCompany(c);
    setName(c.Name ?? '');
    setAddress(c.Address ?? '');
    setTaxID(c.TaxID ?? '');
    setIncorporated(c.IncorporationDate ?? '');
    const [fm, fd] = splitFiscalStart(c.FiscalYearStart);
    setFiscalMonth(fm);
    setFiscalDay(fd);
    setBaseCurrency(c.BaseCurrency ?? 'CAD');
    setAllowed(c.AllowedCurrencies ?? []);
    setLanguage(c.Language ?? 'zh');
    setConflict(false);
  }

  function load() {
    setLoading(true);
    setError('');
    myCompanies()
      .then((r) => {
        const c = (r.companies ?? []).find((x) => x.ID === companyID);
        if (!c) {
          setError(t('profile.loadFail'));
          return;
        }
        show(c);
        const role = (c.Role ?? '').toLowerCase();
        setCanEdit(role === 'owner' || role === 'admin' || role === 'sysadmin' || role === '');
      })
      .catch(() => setError(t('profile.loadFail')))
      .finally(() => setLoading(false));
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(load, [companyID]);

  useLeaveGuard(!!company && canEdit && differs(
    [name, address, taxID, incorporated, fiscalStartValue(fiscalMonth, fiscalDay), baseCurrency, allowed, language],
    [company.Name ?? '', company.Address ?? '', company.TaxID ?? '', company.IncorporationDate ?? '',
      fiscalStartValue(...splitFiscalStart(company.FiscalYearStart)), company.BaseCurrency ?? 'CAD', company.AllowedCurrencies ?? [], company.Language ?? 'zh'],
  ));

  // Currencies that can still be added: not the base, not already selected,
  // not the one currently typed.
  const addable = useMemo(() => {
    const typed = normCurrency(extraCurrency);
    return BASE_CURRENCIES.filter(
      (c) => c !== baseCurrency && !allowed.includes(c) && c !== typed,
    );
  }, [baseCurrency, allowed, extraCurrency]);

  function toggleCurrency(code: string) {
    setAllowed((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code],
    );
  }

  function addTypedCurrency() {
    const code = normCurrency(extraCurrency);
    if (code.length !== 3 || code === baseCurrency) return;
    if (!allowed.includes(code)) setAllowed((prev) => [...prev, code]);
    setExtraCurrency('');
  }

  async function handleSave() {
    if (!name.trim()) {
      setError(t('profile.nameRequired'));
      return;
    }
    setError('');
    setOk('');
    setBusy(true);
    const input: CompanyProfileInput = {
      name: name.trim(),
      address: address.trim(),
      tax_id: taxID.trim(),
      base_currency: baseCurrency,
      fiscal_year_start: fiscalStartValue(fiscalMonth, fiscalDay),
      allowed_currencies: allowed,
      incorporation_date: incorporated,
      language,
      version: company?.Version,
    };
    try {
      const updated = await updateCompanyProfile(companyID, input);
      show(updated);
      offerLang(updated.Language);
      setOk(t('profile.saved'));
    } catch (e) {
      if (isConflict(e)) {
        setConflict(true);
        return;
      }
      const msg = e instanceof Error ? e.message : t('profile.loadFail');
      setError(/role|admin|owner|权限/i.test(msg) ? t('profile.forbidden') : msg);
    } finally {
      setBusy(false);
    }
  }

  // Available base currencies: the curated list plus the current value if it
  // is outside the list (so we never silently discard an existing setting).
  const baseOptions = useMemo(() => {
    const cur = baseCurrency.toUpperCase();
    return BASE_CURRENCIES.includes(cur) ? BASE_CURRENCIES : [cur, ...BASE_CURRENCIES];
  }, [baseCurrency]);

  if (loading) {
    return <div className="page"><main className="content"><p className="muted">{t('common.loading')}</p></main></div>;
  }

  return (
    <div className="page">
      <main className="content">
        <div className="list-head">
          <div>
            <h2>{t('profile.title')}</h2>
            <p className="muted">{t('profile.subtitle')}</p>
          </div>
          {company && <span className="muted">{company.ID.slice(0, 8)}</span>}
        </div>

        {!canEdit && <div className="error">{t('profile.forbidden')}</div>}

        <section className="card" style={{ marginBottom: 14 }}>
          <h3>{t('profile.general')}</h3>
          <div className="form-row">
            <label className="grow">
              {t('profile.name')}
              <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t('profile.namePh')} disabled={!canEdit} />
            </label>
            <label className="grow">
              {t('profile.taxId')}
              <input value={taxID} onChange={(e) => setTaxID(e.target.value)} placeholder={t('profile.taxIdPh')} disabled={!canEdit} />
            </label>
            <label style={{ width: 170 }}>
              {t('profile.incorporated')}
              <DatePicker value={incorporated} onChange={setIncorporated} max={todayStr()} disabled={!canEdit} ariaLabel={t('profile.incorporated')} />
            </label>
          </div>
          <div className="form-row">
            <label className="grow">
              {t('profile.address')}
              <textarea
                value={address}
                onChange={(e) => setAddress(e.target.value)}
                placeholder={t('profile.addressPh')}
                rows={3}
                disabled={!canEdit}
                style={{ width: '100%', padding: '5px 8px', border: '1px solid var(--border)', borderRadius: 6, fontFamily: 'inherit', fontSize: 13, background: '#fff', color: 'var(--text)' }}
              />
            </label>
          </div>
          <div className="form-row">
            <label>
              {t('profile.language')}
              <select value={language} onChange={(e) => setLanguage(e.target.value as Language)} disabled={!canEdit}>
                <option value="zh">中文</option>
                <option value="en">English</option>
              </select>
            </label>
            <span className="muted">{t('profile.languageHint')}</span>
          </div>
        </section>

        <section className="card" style={{ marginBottom: 14 }}>
          <h3>{t('profile.fiscal')}</h3>
          <div className="form-row">
            <label style={{ minWidth: 110 }}>
              {t('profile.fiscalStart')}
              <select
                value={fiscalMonth}
                onChange={(e) => {
                  const m = e.target.value;
                  setFiscalMonth(m);
                  if (Number(fiscalDay) > daysInMonth(m)) setFiscalDay(String(daysInMonth(m)));
                }}
                disabled={!canEdit}
                style={{ width: 100 }}
              >
                {(lang === 'en' ? MONTH_NAMES_EN : MONTH_NAMES_ZH).map((label, i) => (
                  <option key={label} value={String(i + 1)}>{label}</option>
                ))}
              </select>
            </label>
            <label style={{ minWidth: 80 }}>
              {t('profile.fiscalDay')}
              <select value={fiscalDay} onChange={(e) => setFiscalDay(e.target.value)} disabled={!canEdit} style={{ width: 80 }}>
                {Array.from({ length: daysInMonth(fiscalMonth) }, (_, i) => String(i + 1)).map((d) => (
                  <option key={d} value={d}>{d}</option>
                ))}
              </select>
            </label>
            <span className="muted">{t('profile.fiscalHint')}</span>
          </div>
        </section>

        <section className="card" style={{ marginBottom: 14 }}>
          <h3>{t('profile.currency')}</h3>
          <div className="form-row">
            <label style={{ minWidth: 180 }}>
              {t('profile.baseCurrency')}
              <select value={baseCurrency} onChange={(e) => setBaseCurrency(normCurrency(e.target.value))} disabled={!canEdit}>
                {baseOptions.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </label>
            <span className="muted">{t('profile.baseCurrencyHint')}</span>
          </div>

          <label style={{ marginTop: 8 }}>{t('profile.allowed')}</label>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 10 }}>
            {allowed.length === 0 && <span className="muted">{t('profile.noneAllowed')}</span>}
            {allowed.map((code) => (
              <button
                key={code}
                type="button"
                className="ghost primary"
                onClick={() => toggleCurrency(code)}
                disabled={!canEdit}
                title={t('profile.allowedHint')}
              >
                {code} ×
              </button>
            ))}
          </div>
          <div className="form-row" style={{ marginBottom: 0 }}>
            <select value={normCurrency(extraCurrency)} onChange={(e) => setExtraCurrency(e.target.value)} disabled={!canEdit} style={{ width: 120 }}>
              <option value="">—</option>
              {addable.map((c) => <option key={c} value={c}>{c}</option>)}
            </select>
            <button type="button" className="ghost" onClick={addTypedCurrency} disabled={!canEdit || extraCurrency.trim().length === 0}>+</button>
            <span className="muted">{t('profile.allowedHint')}</span>
          </div>
        </section>

        {conflict && <EditConflict onLoad={load} />}
        <div className="form-row">
          <button className="primary" onClick={handleSave} disabled={!canEdit || busy || loading}>
            {busy ? t('profile.saving') : t('profile.save')}
          </button>
        </div>

        <div className="admin-msgs">
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </div>
      </main>
    </div>
  );
}
