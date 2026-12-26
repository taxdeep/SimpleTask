import { FormEvent, useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { listBankAccounts, listBankTransfers, postBankTransfer, voidBankTransaction } from '../lib/api';
import { parseMoney } from '../lib/calc';
import { todayStr } from '../lib/fiscalYear';
import { useIdemKey } from '../lib/idempotency';
import { useLang } from '../lib/i18n';
import { useLeaveGuard } from '../lib/leaveGuard';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import type { BankAccount, BankTransaction } from '../lib/types';
import { confirm } from '../ui';

const money = (s: string | undefined) => fmtUnits(toUnits(s ?? '0'));

/**
 * Transfers between bank accounts (bank plan B6). Between two currencies
 * the amount received is entered as the bank reports it; each foreign side
 * is valued at the day's rate and the difference posts to exchange gain /
 * loss.
 */
export default function BankTransferPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [params] = useSearchParams();
  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  const [transfers, setTransfers] = useState<BankTransaction[]>([]);
  const [from, setFrom] = useState(params.get('from') ?? '');
  // ?to=<card>&amount=<owed> comes from a card's "Make a payment" / a finished
  // card reconciliation.
  const [to, setTo] = useState(params.get('to') ?? '');
  const [date, setDate] = useState(() => todayStr());
  const [amount, setAmount] = useState(params.get('amount') ?? '');
  const [toAmount, setToAmount] = useState('');
  const [desc, setDesc] = useState('');
  const [ref, setRef] = useState('');
  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  useLeaveGuard(touched);
  const idemKey = useIdemKey('bank-transfer');

  async function load() {
    try {
      const [accs, trs] = await Promise.all([listBankAccounts(companyID, true), listBankTransfers(companyID)]);
      setAccounts(accs);
      setTransfers(trs);
      // Paying a card: default to the first active bank account in its currency.
      const card = accs.find((a) => a.id === to);
      if (card && !from) {
        const bank = accs.find((a) => a.is_active && a.kind !== 'credit_card' && a.currency === card.currency);
        if (bank) setFrom(bank.id);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  // A new ?to= / ?from= while the page is open (e.g. the "＋ New" menu's
  // "Pay down credit card"): take it, and the paying account for a card.
  const qTo = params.get('to') ?? '';
  const qFrom = params.get('from') ?? '';
  useEffect(() => {
    if (qFrom) setFrom(qFrom);
    if (!qTo) return;
    setTo(qTo);
    const card = accounts.find((a) => a.id === qTo);
    if (card && !qFrom) {
      const bank = accounts.find((a) => a.is_active && a.kind !== 'credit_card' && a.currency === card.currency);
      if (bank) setFrom(bank.id);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [qTo, qFrom]);

  const active = accounts.filter((a) => a.is_active);
  const byId = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const fromAcc = byId.get(from);
  const toAcc = byId.get(to);
  const cross = !!fromAcc && !!toAcc && fromAcc.currency !== toAcc.currency;
  // The rate the bank applied, for a cross-currency transfer.
  const implied = useMemo(() => {
    const a = parseMoney(amount) ?? 0n, b = parseMoney(toAmount) ?? 0n;
    if (!cross || a <= 0n || b <= 0n) return '';
    return (Number(a) / Number(b)).toFixed(6);
  }, [cross, amount, toAmount]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setError(''); setOk('');
    const out = parseMoney(amount), into = cross ? parseMoney(toAmount) : null;
    if (out === null || out <= 0n || (cross && (into === null || into <= 0n))) {
      setError(t('bank.err.notAmount').replace('{f}', out === null || out <= 0n ? t(cross ? 'transfer.amountOut' : 'bank.amount') : t('transfer.amountIn')));
      return;
    }
    setBusy(true);
    try {
      const res = await postBankTransfer(companyID, {
        from_account_id: from, to_account_id: to, date, amount: plainUnits(out),
        to_amount: into === null ? undefined : plainUnits(into),
        description: desc || t('transfer.defaultDesc').replace('{from}', fromAcc?.name ?? '').replace('{to}', toAcc?.name ?? ''), reference: ref || undefined,
        idempotency_key: idemKey.current,
      });
      idemKey.renew();
      const fx = toUnits(res.fx_amount);
      setOk(`${t('transfer.done')} ${res.doc_no}` + (res.replayed ? ` · ${t('bank.replayed').replace('{n}', '1')}` : '') + (fx !== 0n ? ` · ${fx > 0n ? t('transfer.fxGain') : t('transfer.fxLoss')} ${fmtUnits(fx < 0n ? -fx : fx)}` : ''));
      setAmount(''); setToAmount(''); setDesc(''); setRef(''); setTouched(false);
      await load();
    } catch (err) {
      await load(); // it may be in the list
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function voidTransfer(tr: BankTransaction) {
    if (!(await confirm({ title: t('bank.voidAction'), body: t('transfer.voidConfirm'), confirmLabel: t('bank.voidAction'), danger: true }))) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await voidBankTransaction(companyID, tr.id);
      setOk(t('bank.voided'));
      await load();
    } catch (err) {
      await load(); // it may be void by now
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  // A card shows what it owes (its ledger balance is negative while owed).
  const label = (a: BankAccount) => a.kind === 'credit_card'
    ? `${a.name} · ${a.gl_code} · ${a.currency} (${t('card.owed')} ${fmtUnits(-toUnits(a.balance))})`
    : `${a.name} · ${a.gl_code} · ${a.currency} (${money(a.balance)})`;
  const options = (list: BankAccount[]) => (
    <>
      <optgroup label={t('bank.account')}>
        {list.filter((a) => a.kind !== 'credit_card').map((a) => <option key={a.id} value={a.id}>{label(a)}</option>)}
      </optgroup>
      {list.some((a) => a.kind === 'credit_card') && (
        <optgroup label={t('card.section')}>
          {list.filter((a) => a.kind === 'credit_card').map((a) => <option key={a.id} value={a.id}>{label(a)}</option>)}
        </optgroup>
      )}
    </>
  );
  const name = (id?: string) => (id ? byId.get(id)?.name ?? id : '');

  return (
    <div className="page">
      <main className="content">
        <section className="card">
          <div className="list-head">
            <h2>{t('nav.transfer')}</h2>
            <Link to={`/c/${companyID}/bank`} className="pill">« {t('nav.bank')}</Link>
          </div>
          {active.length < 2 && <p className="muted">{t('transfer.needTwo')}</p>}
          <form onSubmit={submit} onChange={() => setTouched(true)} className="transfer-form">
            <div className="form-row">
              <label className="grow">
                {t('transfer.from')}
                <select value={from} onChange={(e) => setFrom(e.target.value)} required>
                  <option value="">{t('bank.select')}</option>
                  {options(active)}
                </select>
              </label>
              <label className="grow">
                {t('transfer.to')}
                <select value={to} onChange={(e) => setTo(e.target.value)} required>
                  <option value="">{t('bank.select')}</option>
                  {options(active.filter((a) => a.id !== from))}
                </select>
              </label>
            </div>
            <div className="form-row">
              <label>
                {t('bank.date')}
                <input type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
              </label>
              <label>
                {cross ? `${t('transfer.amountOut')} (${fromAcc!.currency})` : `${t('bank.amount')}${fromAcc ? ` (${fromAcc.currency})` : ''}`}
                <input value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0.00" required />
              </label>
              {cross && (
                <label>
                  {`${t('transfer.amountIn')} (${toAcc!.currency})`}
                  <input value={toAmount} onChange={(e) => setToAmount(e.target.value)} placeholder="0.00" required />
                </label>
              )}
              {implied && (
                <span className="muted small transfer-rate">
                  {t('transfer.rate')}: 1 {toAcc!.currency} = {implied} {fromAcc!.currency}
                </span>
              )}
            </div>
            <div className="form-row">
              <label className="grow">
                {t('bank.desc')}
                <input value={desc} onChange={(e) => setDesc(e.target.value)} />
              </label>
              <label>
                {t('transfer.reference')}
                <input value={ref} onChange={(e) => setRef(e.target.value)} />
              </label>
              <button className="primary" type="submit" disabled={busy || !from || !to}>
                {busy ? t('ledger.posting') : t('transfer.submit')}
              </button>
            </div>
            {cross && <p className="muted small">{t('transfer.fxHint')}</p>}
          </form>
          <div className="admin-msgs">
            {error && <div className="error">{error}</div>}
            {ok && <div className="ok">{ok}</div>}
          </div>
        </section>

        <section className="card">
          <h2>{t('transfer.history')}</h2>
          <div className="bank-register-wrap">
            <table className="report bank-register">
              <thead>
                <tr>
                  <th>{t('bank.date')}</th>
                  <th>{t('bank.docNo')}</th>
                  <th>{t('transfer.from')}</th>
                  <th>{t('transfer.to')}</th>
                  <th className="num">{t('transfer.amountOut')}</th>
                  <th className="num">{t('transfer.amountIn')}</th>
                  <th className="num">{t('transfer.fx')}</th>
                  <th>{t('bank.desc')}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {transfers.length === 0 && <tr><td colSpan={9} className="muted">{t('bank.noTx')}</td></tr>}
                {transfers.map((tr) => {
                  const isVoid = tr.status === 'void';
                  const out = toUnits(tr.amount);
                  const fx = toUnits(tr.fx_amount);
                  return (
                    <tr key={tr.id} className={isVoid ? 'voided' : ''}>
                      <td className="nowrap">{tr.date}</td>
                      <td className="nowrap">{tr.doc_no}</td>
                      <td>{name(tr.account_id)}</td>
                      <td>{name(tr.to_account_id)}</td>
                      <td className="num">{fmtUnits(out < 0n ? -out : out)} {byId.get(tr.account_id)?.currency}</td>
                      <td className="num">{money(tr.to_amount)} {byId.get(tr.to_account_id ?? '')?.currency}</td>
                      <td className={`num ${fx < 0n ? 'neg' : fx > 0n ? 'pos' : ''}`}>{fx !== 0n ? fmtUnits(fx) : ''}</td>
                      <td>
                        {tr.description}
                        {tr.reference && <span className="muted"> #{tr.reference}</span>}
                        {isVoid && <span className="badge-muted"> {t('bank.void')}</span>}
                      </td>
                      <td className="nowrap">
                        {!isVoid && (
                          <button className="link danger" type="button" disabled={busy} onClick={() => voidTransfer(tr)}>{t('bank.voidAction')}</button>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      </main>
    </div>
  );
}
