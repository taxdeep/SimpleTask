import { FormEvent, useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  createBankAccount,
  listBankAccounts,
  listBankTransactions,
  postBankTransaction,
  listTaxCodes,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import type { BankAccount, BankTransaction } from '../lib/types';
import LineGrid, { parseAmount } from '../components/LineGrid';
import Combobox from '../components/Combobox';
import { useCompanyCurrencies } from '../lib/currencies';
import { taxOptions } from '../lib/partyLabel';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import type { TaxCode } from '../lib/api';

/** One editable bank transaction line (Excel-style batch entry). */
interface DraftTx {
  id: number;
  date: string;
  desc: string;
  dir: 'in' | 'out';
  amount: string;
  counter: string;
  /** Tax code; the amount then includes the tax. */
  tax: string;
}
let nextTxId = 1;
function mkTx(date: string): DraftTx {
  return { id: nextTxId++, date, desc: '', dir: 'in', amount: '', counter: '', tax: '' };
}

/** Bank page with an Excel-style transaction grid (QuickBooks/Sage-like). */
export default function BankPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  // ?account=<id> (from the global search) preselects a bank account.
  const [params] = useSearchParams();
  const wantedId = params.get('account') ?? '';
  const [selectedId, setSelectedId] = useState(wantedId);
  const [txs, setTxs] = useState<BankTransaction[]>([]);
  // Chart of accounts, for the counter-account picker.
  const chart = useChartAccounts(companyID);
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);

  // new account form
  const [accName, setAccName] = useState('');
  const [accNo, setAccNo] = useState('');
  const cur = useCompanyCurrencies(companyID);
  const [accCur, setAccCur] = useState('');
  const [opening, setOpening] = useState('0.00');

  // new transaction batch grid
  const [txDate] = useState(() => todayStr());
  const [txLines, setTxLines] = useState<DraftTx[]>(() => [mkTx(todayStr())]);

  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  async function refresh() {
    try {
      const list = await listBankAccounts(companyID);
      setAccounts(list ?? []);
      // Default to the first account, also when ?account= names an unknown one.
      if (list && list.length > 0 && !list.some((a) => a.id === selectedId)) {
        setSelectedId(list[0].id);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  async function loadTx(accountId: string) {
    try {
      const txs = await listBankTransactions(companyID, accountId);
      setTxs(txs ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.loadFailed'));
    }
  }

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID]);

  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(() => {});
  }, [companyID]);


  useEffect(() => {
    if (wantedId) setSelectedId(wantedId);
  }, [wantedId]);

  useEffect(() => {
    if (selectedId) {
      loadTx(selectedId);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId]);

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    setBusy(true);
    try {
      const acc = await createBankAccount(companyID, {
        name: accName, account_number: accNo, currency: accCur || cur.base, opening_balance: opening,
      });
      setAccName(''); setAccNo(''); setOpening('0.00');
      setOk(t('bank.addAccount') + ' ✓');
      await refresh();
      if (acc.id) setSelectedId(acc.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function updateTx(id: number, patch: Partial<DraftTx>) {
    setTxLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  }

  function addTx() {
    setTxLines((ls) => [...ls, mkTx(txDate)]);
  }

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Column order matches
   * the visual grid: date, description, deposit, withdraw, counter. A value in
   * the deposit column sets dir='in'; a value in the withdraw column sets
   * dir='out'. The grid is grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setTxLines((ls) => {
      const need = startRow + data.length;
      const next = ls.slice();
      while (next.length < need) next.push(mkTx(txDate));
      data.forEach((rowVals, i) => {
        const target = next[startRow + i];
        if (!target) return;
        if (rowVals[0] !== undefined && rowVals[0].trim()) target.date = rowVals[0].trim();
        if (rowVals[1] !== undefined) target.desc = rowVals[1].trim();
        // Deposit column: amount in, dir 'in'. Withdraw column: dir 'out'.
        if (rowVals[2] !== undefined && rowVals[2].trim()) {
          target.dir = 'in';
          target.amount = rowVals[2].trim();
        } else if (rowVals[3] !== undefined && rowVals[3].trim()) {
          target.dir = 'out';
          target.amount = rowVals[3].trim();
        }
        if (rowVals[4] !== undefined) target.counter = rowVals[4].trim();
        if (rowVals[5] !== undefined) target.tax = rowVals[5].trim();
      });
      return next;
    });
  }

  /** Fill handle: copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    setTxLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkTx(txDate));
      for (let i = startRow + 1; i <= endRow; i++) {
        const l = next[i];
        if (col === 0) next[i] = { ...l, date: value };
        else if (col === 1) next[i] = { ...l, desc: value };
        else if (col === 2) next[i] = { ...l, dir: 'in' as const, amount: value };
        else if (col === 3) next[i] = { ...l, dir: 'out' as const, amount: value };
        else if (col === 4) next[i] = { ...l, counter: value };
        else if (col === 5) next[i] = { ...l, tax: value };
      }
      return next;
    });
  }

  /** Post every non-empty line, one at a time (bank tx is per-entry). */
  async function handlePostTx(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    const valid = txLines.filter((l) => l.amount && parseAmount(l.amount) !== 0 && l.counter);
    if (valid.length === 0) {
      setError(t('bank.errEmpty'));
      return;
    }
    setBusy(true);
    let done = 0;
    try {
      for (const l of valid) {
        const n = parseAmount(l.amount);
        const signed = l.dir === 'in' ? n.toFixed(2) : (-n).toFixed(2);
        await postBankTransaction(companyID, {
          account_id: selectedId,
          date: l.date,
          description: l.desc,
          amount: signed,
          counter_account: l.counter,
          tax_code: l.tax || undefined,
          idempotency_key: `bank:web:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
        });
        done++;
      }
      setTxLines([mkTx(txDate)]);
      setOk(t('bank.post') + ' ✓ ' + t('bank.postedCount').replace('{n}', String(done)));
      await Promise.all([refresh(), loadTx(selectedId)]);
    } catch (err) {
      setError(err instanceof Error ? err.message : t('bank.postFailedPartial').replace('{n}', String(done)));
    } finally {
      setBusy(false);
    }
  }

  const selected = accounts.find((a) => a.id === selectedId);
  // The counter account takes the bank account's currency: a base account,
  // or a foreign one in the same currency; never the bank account itself.
  const counterOptions = useMemo(() => postableOptions(
    chart.accounts.filter((a) => a.code !== selected?.gl_code),
    { currency: selected?.currency || cur.base, base: cur.base },
  ), [chart.accounts, selected?.gl_code, selected?.currency, cur.base]);

  return (
    <div className="page">
      <main className="content bank-grid">
        {/* ── New account ─────────────────────────────────────────────── */}
        <section className="card">
          <h2>{t('bank.addAccount')}</h2>
          <form onSubmit={handleCreateAccount}>
            <label>
              {t('bank.name')}
              <input value={accName} onChange={(e) => setAccName(e.target.value)} required placeholder={t('bank.name')} />
            </label>
            <label>
              {t('bank.number')}
              <input value={accNo} onChange={(e) => setAccNo(e.target.value)} />
            </label>
            <div className="form-row">
              <label>
                {t('bank.currency')}
                <select value={accCur || cur.base} onChange={(e) => setAccCur(e.target.value)} className="w-90">
                  {cur.codes.map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </label>
              <label className="grow">
                {t('bank.opening')}
                <input value={opening} onChange={(e) => setOpening(e.target.value)} className="w-60" />
              </label>
            </div>
            <button className="primary" type="submit" disabled={busy}>{t('bank.addAccount')}</button>
          </form>
        </section>

        {/* ── Account list + balance ──────────────────────────────────── */}
        <section className="card list-card">
          <h2>{t('bank.account')}</h2>
          {accounts.length === 0 && <p className="muted">{t('bank.empty')}</p>}
          {accounts.map((a) => (
            <button
              key={a.id}
              className={`bank-row ${a.id === selectedId ? 'active' : ''}`}
              onClick={() => setSelectedId(a.id)}
              type="button"
            >
              <div>
                <strong>{a.name}</strong>
                <span className="muted">{a.account_number ? `${a.account_number} · ${a.currency}` : a.currency}</span>
              </div>
              <b>{a.balance} {a.currency}</b>
            </button>
          ))}
        </section>

        {/* ── Transactions: Excel-style batch grid ───────────────────── */}
        <section className="card list-card bank-tx">
          <h2>{t('bank.tx')} — {selected?.name || '—'}</h2>
          <form onSubmit={handlePostTx}>
            <LineGrid
              rows={txLines}
              keyOf={(l) => String(l.id)}
              onRemove={(idx) => setTxLines((ls) => (ls.length > 1 ? ls.filter((x) => x.id !== txLines[idx].id) : ls))}
              onEnterNewLine={addTx}
              onPasteGrid={pasteGrid}
              onFillDown={fillDown}
              cols={[
                {
                  title: t('bank.date'),
                  width: 130,
                  get: (l) => l.date,
                  set: (l, v) => updateTx(l.id, { date: v }),
                  kind: 'date',
                },
                {
                  title: t('bank.desc'),
                  className: 'grow',
                  get: (l) => l.desc,
                  set: (l, v) => updateTx(l.id, { desc: v }),
                  kind: 'text',
                },
                {
                  title: t('bank.deposit'),
                  className: 'num',
                  width: 120,
                  get: (l) => (l.dir === 'in' ? l.amount : ''),
                  set: (l, v) => updateTx(l.id, { dir: 'in', amount: v }),
                  kind: 'amount',
                  placeholder: '0.00',
                },
                {
                  title: t('bank.withdraw'),
                  className: 'num',
                  width: 120,
                  get: (l) => (l.dir === 'out' ? l.amount : ''),
                  set: (l, v) => updateTx(l.id, { dir: 'out', amount: v }),
                  kind: 'amount',
                  placeholder: '0.00',
                },
                {
                  title: t('bank.counter'),
                  width: 200,
                  get: (l) => l.counter,
                  render: (l) => (
                    <Combobox className="cell" arrowOpens={false} value={l.counter} onChange={(v) => updateTx(l.id, { counter: v })} options={counterOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
                  ),
                },
                {
                  title: t('bank.taxCode'),
                  width: 150,
                  get: (l) => l.tax,
                  render: (l) => (
                    <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => updateTx(l.id, { tax: v })} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                  ),
                },
              ]}
            />

            <div className="entry-actions">
              <button className="ghost" type="button" onClick={addTx}>+ {t('doc.addLine')}</button>
              <span className="muted small">{t('common.pasteHint')} · {t('bank.taxHint')}</span>
              <div className="totals">
                <span className="lbl">{t('bank.deposit')}</span>
                <b>{txLines.filter((l) => l.dir === 'in').reduce((s, l) => s + parseAmount(l.amount), 0).toFixed(2)}</b>
                <span className="lbl">{t('bank.withdraw')}</span>
                <b>{txLines.filter((l) => l.dir === 'out').reduce((s, l) => s + parseAmount(l.amount), 0).toFixed(2)}</b>
              </div>
              <button className="primary" type="submit" disabled={busy || !selectedId}>
                {busy ? t('ledger.posting') : t('bank.post')}
              </button>
            </div>
          </form>

          <table className="report" style={{ marginTop: 12 }}>
            <thead>
              <tr>
                <th>{t('bank.date')}</th>
                <th>{t('bank.desc')}</th>
                <th className="num">{t('bank.amount')}</th>
                <th>{t('doc.tax')}</th>
                <th>{t('doc.status')}</th>
              </tr>
            </thead>
            <tbody>
              {txs.length === 0 && (
                <tr><td colSpan={5} className="muted">{t('bank.noTx')}</td></tr>
              )}
              {txs.map((tx) => (
                <tr key={tx.id}>
                  <td>{tx.date}</td>
                  <td>{tx.description}</td>
                  <td className={`num ${parseFloat(tx.amount) < 0 ? 'neg' : 'pos'}`}>{tx.amount}</td>
                  <td>{tx.tax_code || ''}</td>
                  <td>{tx.status}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>

        <p className="muted small recon-hint">{t('recon.depositHint')}</p>
        <Link to={`/c/${companyID}/reconcile${selectedId ? `?account=${encodeURIComponent(selectedId)}` : ''}`} className="pill">
          ✅ {t('nav.reconcile')} »
        </Link>

        <div className="admin-msgs">
          {error && <div className="error">{error}</div>}
          {ok && <div className="ok">{ok}</div>}
        </div>
      </main>
    </div>
  );
}
