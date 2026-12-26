import { useEffect, useState, type FormEvent } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { listCheques, listChequeBooks, releaseCheque, setNextCheque, spoilCheque, type Cheque, type ChequeBook } from '../lib/cheques';
import { todayStr } from '../lib/fiscalYear';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { useCompany } from '../lib/useCompany';
import { Badge, Button, confirm, DatePicker, Select, toast } from '../ui';
import ActionError from '../components/ActionError';
import EmptyRow from '../components/EmptyRow';

const PAGE = 100;

/**
 * The cheque register of one account: every number used by vendor payments,
 * payroll and bank withdrawals, the spoiled ones, and the next number.
 */
export default function ChequesPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { company } = useCompany(companyID);
  const role = company?.Role ?? '';
  const isAdmin = ['owner', 'admin', 'sysadmin'].includes(role);
  const canWrite = isAdmin || role === 'accountant';
  const [params, setParams] = useSearchParams();
  const [books, setBooks] = useState<ChequeBook[] | null>(null);
  const [items, setItems] = useState<Cheque[]>([]);
  const [total, setTotal] = useState(0);
  const [limit, setLimit] = useState(PAGE);
  const [q, setQ] = useState('');
  const [status, setStatus] = useState('');
  const [round, setRound] = useState(0);
  const [loading, setLoading] = useState(true);
  const [form, setForm] = useState<'' | 'next' | 'spoil'>('');
  const [number, setNumber] = useState('');
  const [date, setDate] = useState(todayStr);
  const [memo, setMemo] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const fail = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));

  const book = books?.find((b) => b.account === params.get('account')) ?? books?.find((b) => b.next) ?? books?.[0];
  const account = book?.account ?? '';

  useEffect(() => {
    let live = true;
    listChequeBooks(companyID).then((b) => live && setBooks(b ?? [])).catch((e) => live && fail(e));
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, round]);

  useEffect(() => {
    if (!account) return;
    let live = true;
    setLoading(true);
    const timer = setTimeout(() => {
      listCheques(companyID, { account, q: q.trim(), status, limit })
        .then((p) => { if (live) { setItems(p.items); setTotal(p.total); } })
        .catch((e) => live && fail(e))
        .finally(() => live && setLoading(false));
    }, q ? 200 : 0);
    return () => { live = false; clearTimeout(timer); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, account, q, status, limit, round]);

  function open(f: 'next' | 'spoil') {
    setForm(form === f ? '' : f);
    setNumber(book?.next ?? '');
    setMemo('');
    setError('');
  }

  async function run(fn: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError('');
    try {
      await fn();
      setForm('');
      setRound((n) => n + 1);
      toast.success(done);
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const no = number.trim();
    if (form === 'next') run(() => setNextCheque(companyID, account, no), t('cheque.nextSaved'));
    else run(() => spoilCheque(companyID, { account, number: no, date, memo }), t('cheque.spoiled').replace('{no}', no));
  }

  async function release(c: Cheque) {
    if (await confirm({ title: t('cheque.release'), body: t('cheque.releaseConfirm').replace('{no}', c.number), confirmLabel: t('cheque.release'), danger: true })) {
      run(() => releaseCheque(companyID, c.id), t('cheque.released').replace('{no}', c.number));
    }
  }

  function link(c: Cheque): string {
    if (c.source === 'ap') return `/c/${companyID}/ap/payments/${c.doc_id}`;
    if (c.source === 'payroll') return isAdmin ? `/c/${companyID}/payroll?run=${c.doc_id}` : '';
    return c.source === 'bank' ? `/c/${companyID}/cheques/${c.doc_id}` : '';
  }

  return (
    <div className="page">
      <main className="content fx-page chq-page">
        <div className="ops-head">
          <h2>{t('nav.cheques')}</h2>
          <div className="grow" />
          {canWrite && book && <Button onClick={() => open('spoil')}>{t('cheque.spoil')}</Button>}
          {canWrite && book?.is_active && <Link className="btn-primary-link" to={`/c/${companyID}/cheques/new?account=${encodeURIComponent(account)}&new=cheque`}>{t('chq.write')}</Link>}
        </div>
        <ActionError text={error} />
        {!books && !error && <p className="muted">{t('common.loading')}</p>}
        {books && !book && <section className="card"><p className="muted">{t('cheque.noAccount')} <Link to={`/c/${companyID}/bank`}>{t('nav.bankAccounts')}</Link></p></section>}
        {book && (
          <section className="card list-card">
            <div className="report-filters chq-filters">
              <label className="report-filter chq-account">
                <span>{t('cheque.account')}</span>
                <Select value={account} ariaLabel={t('cheque.account')}
                  onChange={(v) => { setParams({ account: v }, { replace: true }); setForm(''); setLimit(PAGE); }}
                  options={books!.map((b) => ({ value: b.account, label: `${b.account} · ${b.name}` }))} />
              </label>
              <label className="report-filter">
                <span>{t('doc.status')}</span>
                <Select value={status} ariaLabel={t('doc.status')} onChange={setStatus}
                  options={[{ value: '', label: t('cheque.all') }, { value: 'issued', label: t('cheque.issued') }, { value: 'void', label: t('cheque.void') }]} />
              </label>
              <label className="report-filter chq-search">
                <span>{t('journal.search')}</span>
                <input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('cheque.searchPh')} autoComplete="off" />
              </label>
              <div className="chq-next">
                <span className="muted small">{t('cheque.next')}</span>
                <b>{book.next || '—'}</b>
                {isAdmin && <button className="link" type="button" onClick={() => open('next')}>{t('cheque.change')}</button>}
              </div>
            </div>
            {form && (
              <form className="form-row chq-form" onSubmit={submit}>
                <label>
                  {t(form === 'next' ? 'cheque.next' : 'cheque.number')}
                  <input className="w-120" value={number} inputMode="numeric" maxLength={12} required autoFocus autoComplete="off" onChange={(e) => setNumber(e.target.value)} />
                </label>
                {form === 'spoil' && (
                  <>
                    <div className="fld"><span>{t('bank.date')}</span><DatePicker value={date} onChange={setDate} ariaLabel={t('bank.date')} /></div>
                    <label className="grow">{t('cheque.reason')}<input value={memo} onChange={(e) => setMemo(e.target.value)} placeholder={t('cheque.reasonPh')} /></label>
                  </>
                )}
                <Button variant="primary" type="submit" disabled={busy}>{t('common.save')}</Button>
                <Button type="button" onClick={() => setForm('')}>{t('common.cancel')}</Button>
                <span className="muted small chq-hint">{t(form === 'next' ? 'cheque.nextHint' : 'cheque.spoilHint')}</span>
              </form>
            )}
            <table className={`report journal${loading && items.length ? ' stale' : ''}`}>
              <thead>
                <tr>
                  <th>{t('cheque.number')}</th>
                  <th>{t('bank.date')}</th>
                  <th>{t('cheque.payee')}</th>
                  <th>{t('journal.source')}</th>
                  <th className="num">{t('bank.amount')}</th>
                  <th>{t('doc.status')}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {items.length === 0 && (
                  <EmptyRow cols={7} loading={loading} onClear={q || status ? () => { setQ(''); setStatus(''); } : undefined} title={t('cheque.empty')} />
                )}
                {items.map((c) => {
                  const to = link(c);
                  const source = t(`cheque.src.${c.source}` as TKey);
                  return (
                    <tr key={c.id} className={c.status === 'void' ? 'voided' : ''}>
                      <td className="nowrap"><b>{c.number}</b></td>
                      <td className="nowrap">{c.date}</td>
                      <td>{[c.payee, c.memo].filter(Boolean).join(' · ') || '—'}</td>
                      <td className="nowrap">{to ? <Link to={to}>{source}</Link> : source}</td>
                      <td className="num">{c.amount ? `${fmtUnits(toUnits(c.amount))}${c.currency !== company?.BaseCurrency ? ` ${c.currency}` : ''}` : '—'}</td>
                      <td className="nowrap">
                        <Badge tone={c.status === 'void' ? 'neutral' : c.cleared ? 'success' : 'info'}>
                          {t(c.status === 'void' ? 'cheque.void' : c.cleared ? 'cheque.cleared' : 'cheque.issued')}
                        </Badge>
                      </td>
                      <td className="nowrap">
                        {isAdmin && c.status === 'void' && <button className="link" type="button" disabled={busy} onClick={() => release(c)}>{t('cheque.release')}</button>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {items.length < total && limit < 500 && (
              <button className="ghost" type="button" disabled={loading} onClick={() => setLimit((n) => Math.min(500, n + PAGE))}>{t('journal.more')} ({items.length}/{total})</button>
            )}
            {items.length < total && limit >= 500 && <p className="muted small">{t('cheque.searchMore').replace('{n}', String(total))}</p>}
            <p className="muted small">{t('cheque.intro')}</p>
          </section>
        )}
      </main>
    </div>
  );
}
