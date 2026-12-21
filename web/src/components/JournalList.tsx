import { Fragment, useCallback, useEffect, useState } from 'react';
import {
  getJournalEntry,
  listJournal,
  reverseEntry,
  type JournalEntry,
  type JournalEntryDetail,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import Combobox, { type ComboOption } from './Combobox';
import { fmtAmount } from './LineGrid';

const PAGE = 50;

/** Labels of the modules that post entries; others show their raw name. */
export const MODULE_LABEL: Record<string, TKey> = {
  ar: 'journal.src.ar',
  ap: 'journal.src.ap',
  bank: 'journal.src.bank',
  payroll: 'journal.src.payroll',
  fx: 'journal.src.fx',
};

/** "1234.5000" → "1,234.50"; amounts arrive as exact strings (ADR D2). */
function amt(s: string): string {
  const n = parseFloat(s || '0');
  return n ? fmtAmount(n) : '';
}

/**
 * JournalList — the posted journal entries of a fiscal year, newest first,
 * with search, an account filter, the entry detail on click, and reversal of
 * entries typed in by hand. Entries a module posted (invoices, payments, pay
 * runs…) are reversed in that module, so they show no reverse button.
 */
export default function JournalList({
  companyID,
  year,
  accounts,
  refreshKey,
  onReversed,
}: {
  companyID: string;
  year: number;
  accounts: ComboOption[];
  /** Bumped by the parent after it posts an entry, to reload the list. */
  refreshKey: number;
  onReversed?: () => void;
}) {
  const { t } = useLang();
  const [q, setQ] = useState('');
  const [account, setAccount] = useState('');
  const [items, setItems] = useState<JournalEntry[]>([]);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [openID, setOpenID] = useState('');
  const [detail, setDetail] = useState<JournalEntryDetail | null>(null);
  const [revDate, setRevDate] = useState(() => todayStr());
  const [revReason, setRevReason] = useState('');
  const [revBusy, setRevBusy] = useState(false);
  const [revMsg, setRevMsg] = useState('');

  const load = useCallback(
    async (offset: number) => {
      setLoading(true);
      setError('');
      try {
        const page = await listJournal(companyID, { fiscal_year: year, q: q.trim(), account, limit: PAGE, offset });
        setItems((prev) => (offset === 0 ? page.items : [...prev, ...page.items]));
        setTotal(page.total);
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      } finally {
        setLoading(false);
      }
    },
    [companyID, year, q, account],
  );

  // Reload on filter change (search debounced) and after a posting.
  useEffect(() => {
    const h = setTimeout(() => load(0), 250);
    return () => clearTimeout(h);
  }, [load, refreshKey]);

  async function toggle(id: string) {
    setRevMsg('');
    if (openID === id) {
      setOpenID('');
      setDetail(null);
      return;
    }
    setOpenID(id);
    setDetail(null);
    setRevDate(todayStr());
    setRevReason('');
    try {
      setDetail(await getJournalEntry(companyID, id));
    } catch (e) {
      setRevMsg(e instanceof Error ? e.message : String(e));
    }
  }

  async function reverse(d: JournalEntryDetail) {
    setRevBusy(true);
    setRevMsg('');
    try {
      const res = await reverseEntry(companyID, d.id, {
        reverse_date: revDate,
        reason: revReason.trim() || `${t('journal.reverseOf')} #${d.entry_no}`,
        idempotency_key: `web:rev:${d.id}`,
      });
      setOpenID('');
      setDetail(null);
      await load(0);
      setError('');
      setRevMsg(`${t('journal.reversedOk')} #${res.entry_no}`);
      onReversed?.();
    } catch (e) {
      setRevMsg(e instanceof Error ? e.message : String(e));
    } finally {
      setRevBusy(false);
    }
  }

  function source(e: JournalEntry): string {
    if (e.source_module === 'gl' || e.source_module === '') {
      if (e.entry_type === 'reversal') return t('journal.src.reversal');
      if (e.source_id === 'month-end') return t('journal.src.monthEnd');
      if (e.source_id === 'year-end') return t('journal.src.yearEnd');
      return t('journal.src.manual');
    }
    const key = MODULE_LABEL[e.source_module];
    return key ? t(key) : e.source_module;
  }

  function status(e: JournalEntry) {
    if (e.reversed_by_id) return <span className="muted">{t('journal.reversedBy')} #{e.reversed_by_no}</span>;
    if (e.reverses_id) return <span className="muted">{t('journal.reverses')} #{e.reverses_no}</span>;
    return null;
  }

  return (
    <div>
      <div className="entry-head">
        <div className="fld grow">
          <span>{t('journal.search')}</span>
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('journal.searchPh')} />
        </div>
        <div className="fld">
          <span>{t('ledger.account')}</span>
          <Combobox
            className="w-220"
            value={account}
            onChange={setAccount}
            options={accounts}
            placeholder={t('journal.allAccounts')}
            noMatchText={t('search.noMatch')}
          />
        </div>
        {account && (
          <button className="ghost" onClick={() => setAccount('')}>
            {t('journal.clear')}
          </button>
        )}
        <span className="muted small journal-count">
          {t('journal.count').replace('{n}', String(total))}
        </span>
      </div>

      {error && <div className="error">{error}</div>}
      {revMsg && !openID && <div className="ok">{revMsg}</div>}

      <table className="report journal">
        <thead>
          <tr>
            <th>{t('ledger.entryId')}</th>
            <th>{t('ledger.date')}</th>
            <th>{t('ledger.entryType')}</th>
            <th>{t('ledger.memo')}</th>
            <th>{t('journal.source')}</th>
            <th className="num">{t('journal.amount')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {items.length === 0 && !loading && (
            <tr>
              <td colSpan={7} className="muted">{t('doc.empty')}</td>
            </tr>
          )}
          {items.map((e) => (
            <Fragment key={e.id}>
              <tr className={`clickable${openID === e.id ? ' row-active' : ''}`} onClick={() => toggle(e.id)}>
                <td>#{e.entry_no}</td>
                <td>{e.entry_date}</td>
                <td>{t(`journal.type.${e.entry_type}`)}</td>
                <td>{e.memo}</td>
                <td>{source(e)}</td>
                <td className="num">{amt(e.total)}</td>
                <td>{status(e)}</td>
              </tr>
              {openID === e.id && (
                <tr className="journal-detail">
                  <td colSpan={7}>
                    {!detail ? (
                      revMsg ? <div className="error">{revMsg}</div> : <span className="muted">…</span>
                    ) : (
                      <EntryDetail
                        d={detail}
                        revDate={revDate}
                        setRevDate={setRevDate}
                        revReason={revReason}
                        setRevReason={setRevReason}
                        busy={revBusy}
                        msg={revMsg}
                        onReverse={() => reverse(detail)}
                        sourceLabel={source(detail)}
                      />
                    )}
                  </td>
                </tr>
              )}
            </Fragment>
          ))}
        </tbody>
      </table>
      {items.length < total && (
        <button className="ghost" disabled={loading} onClick={() => load(items.length)}>
          {t('journal.more')} ({items.length}/{total})
        </button>
      )}
    </div>
  );
}

function EntryDetail({
  d,
  revDate,
  setRevDate,
  revReason,
  setRevReason,
  busy,
  msg,
  onReverse,
  sourceLabel,
}: {
  d: JournalEntryDetail;
  revDate: string;
  setRevDate: (v: string) => void;
  revReason: string;
  setRevReason: (v: string) => void;
  busy: boolean;
  msg: string;
  onReverse: () => void;
  sourceLabel: string;
}) {
  const { t } = useLang();
  const foreign = d.lines.some((l) => parseFloat(l.rate) !== 1);
  const taxed = d.lines.some((l) => l.tax_code);
  return (
    <div className="journal-detail-body">
      <table className="report">
        <thead>
          <tr>
            <th>{t('ledger.account')}</th>
            <th className="num">{t('ledger.debit')}</th>
            <th className="num">{t('ledger.credit')}</th>
            {foreign && <th>{t('ledger.currency')}</th>}
            {foreign && <th className="num">{t('ledger.rate')}</th>}
            {foreign && <th className="num">{t('journal.baseDebit')}</th>}
            {foreign && <th className="num">{t('journal.baseCredit')}</th>}
            {taxed && <th>{t('doc.tax')}</th>}
          </tr>
        </thead>
        <tbody>
          {d.lines.map((l, i) => (
            <tr key={i}>
              <td>
                {l.account_code} · {l.account_name}
              </td>
              <td className="num">{amt(l.debit)}</td>
              <td className="num">{amt(l.credit)}</td>
              {foreign && <td>{l.currency}</td>}
              {foreign && <td className="num">{parseFloat(l.rate)}</td>}
              {foreign && <td className="num">{amt(l.base_debit)}</td>}
              {foreign && <td className="num">{amt(l.base_credit)}</td>}
              {taxed && <td>{l.tax_code}</td>}
            </tr>
          ))}
        </tbody>
      </table>

      {d.reversible ? (
        <div className="entry-head journal-reverse">
          <div className="fld">
            <span>{t('journal.reverseDate')}</span>
            <input type="date" value={revDate} onChange={(e) => setRevDate(e.target.value)} className="w-120" />
          </div>
          <div className="fld grow">
            <span>{t('journal.reverseReason')}</span>
            <input
              value={revReason}
              onChange={(e) => setRevReason(e.target.value)}
              placeholder={`${t('journal.reverseOf')} #${d.entry_no}`}
            />
          </div>
          <button className="danger" disabled={busy || !revDate} onClick={onReverse}>
            {busy ? '…' : t('ledger.reverse')}
          </button>
        </div>
      ) : (
        <p className="muted small">
          {d.reversed_by_id
            ? `${t('journal.reversedBy')} #${d.reversed_by_no}`
            : d.entry_type === 'closing' || d.entry_type === 'reversal'
              ? t('journal.noReverseSystem')
              : t('journal.noReverseModule').replace('{m}', sourceLabel)}
        </p>
      )}
      {msg && <div className="error">{msg}</div>}
    </div>
  );
}
