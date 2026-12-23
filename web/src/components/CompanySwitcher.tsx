import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Check, ChevronDown } from 'lucide-react';
import { myCompanies } from '../lib/api';
import { useLang } from '../lib/i18n';
import type { Company } from '../lib/types';

/** localStorage: company ids, last opened first, and how many books the menu lists. */
const RECENT = 'citus.books.recent';
const SHOW = 'citus.books.show';
const SIZES = [5, 10, 15, 20, 25];

function readRecent(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT) ?? '[]');
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : [];
  } catch {
    return [];
  }
}
const readShow = () => {
  const n = Number(localStorage.getItem(SHOW));
  return SIZES.includes(n) ? n : 10;
};

/**
 * The company name in the toolbar: a menu of the books the user may open,
 * last opened first and then by name. It lists as many as the user chose;
 * the search box finds the rest.
 */
export default function CompanySwitcher({ companyID, name }: { companyID?: string; name?: string }) {
  const { t } = useLang();
  const location = useLocation();
  const [open, setOpen] = useState(false);
  const [books, setBooks] = useState<Company[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [query, setQuery] = useState('');
  const [show, setShow] = useState(readShow);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!companyID) return;
    localStorage.setItem(RECENT, JSON.stringify([companyID, ...readRecent().filter((x) => x !== companyID)].slice(0, 50)));
  }, [companyID]);

  // Read on each open, so a new company shows up.
  useEffect(() => {
    if (!open) return;
    setQuery('');
    setFailed(false);
    myCompanies().then((r) => setBooks(r.companies ?? [])).catch(() => setFailed(true));
  }, [open]);

  useEffect(() => setOpen(false), [location.pathname, location.search]);
  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', away);
    return () => document.removeEventListener('mousedown', away);
  }, [open]);

  const ready = books !== null;
  useEffect(() => {
    if (open && ready) box.current?.querySelector<HTMLElement>('.co-search, .co-item')?.focus();
  }, [open, ready]);

  const all = books ?? [];
  const recent = readRecent();
  const rank = (c: Company) => {
    const i = recent.indexOf(c.ID);
    return i < 0 ? recent.length : i;
  };
  const q = query.trim().toLowerCase();
  const found = all
    .filter((c) => c.Name.toLowerCase().includes(q))
    .sort((a, b) => rank(a) - rank(b) || a.Name.localeCompare(b.Name));
  const listed = found.slice(0, show);

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key === 'Escape') {
      setOpen(false);
      button.current?.focus();
      return;
    }
    const target = e.target as HTMLElement;
    const typing = target.classList.contains('co-search');
    const items = [...(box.current?.querySelectorAll<HTMLElement>('.co-item') ?? [])];
    if (e.key === 'Enter' && typing) {
      e.preventDefault();
      items[0]?.click();
      return;
    }
    if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || target.tagName === 'SELECT' || items.length === 0) return;
    e.preventDefault();
    const at = items.indexOf(target) + (e.key === 'ArrowDown' ? 1 : -1);
    if (at < 0) (box.current?.querySelector<HTMLElement>('.co-search') ?? items[0]).focus();
    else items[Math.min(at, items.length - 1)].focus();
  }

  return (
    <div className="co-switch" ref={box} onKeyDown={onKeyDown}>
      <button
        ref={button}
        type="button"
        className={`shell-brand${open ? ' open' : ''}`}
        aria-haspopup="true"
        aria-expanded={open}
        title={t('books.switch')}
        onClick={() => setOpen((o) => !o)}
      >
        <span>{name || t('nav.companies')}</span>
        <ChevronDown size={14} aria-hidden />
      </button>
      {open && (
        <div className="co-panel">
          {failed && <div className="error">{t('common.loadFailed')}</div>}
          {!ready && !failed && <div className="co-note muted">{t('common.loading')}</div>}
          {all.length > SIZES[0] && (
            <input className="co-search" value={query} placeholder={t('books.search')} aria-label={t('books.search')}
              autoComplete="off" spellCheck={false} onChange={(e) => setQuery(e.target.value)} />
          )}
          <div className="co-list">
            {listed.map((c) => (
              <Link key={c.ID} to={`/c/${c.ID}`} className="co-item" title={c.Name}
                aria-current={c.ID === companyID || undefined} onClick={() => setOpen(false)}>
                <Check size={14} aria-hidden className={c.ID === companyID ? '' : 'off'} />
                <span className="co-name">{c.Name}</span>
                <span className="muted small">{c.BaseCurrency}</span>
              </Link>
            ))}
            {ready && listed.length === 0 && <div className="co-note muted">{t('search.noResults')}</div>}
          </div>
          {found.length > listed.length && (
            <div className="co-note muted small">{t('books.more').replace('{n}', String(found.length - listed.length))}</div>
          )}
          <div className="co-foot">
            <Link to="/companies">{t('books.all')}{ready && ` (${all.length})`}</Link>
            {all.length > SIZES[0] && (
              <label>
                {t('books.show')}
                <select value={show} onChange={(e) => {
                  setShow(Number(e.target.value));
                  localStorage.setItem(SHOW, e.target.value);
                }}>
                  {SIZES.map((n) => <option key={n} value={n}>{n}</option>)}
                </select>
              </label>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
