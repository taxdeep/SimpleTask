import { FormEvent, useEffect, useMemo, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  bankRegister,
  createBankAccount,
  deactivateBankAccount,
  listBankAccounts,
  postBankTransaction,
  reactivateBankAccount,
  updateBankAccount,
  voidBankTransaction,
  listTaxCodes,
} from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useLang } from '../lib/i18n';
import type { BankAccount, RegisterLine } from '../lib/types';
import LineGrid, { parseAmount } from '../components/LineGrid';
import Combobox from '../components/Combobox';
import { MODULE_LABEL } from '../components/JournalList';
import { useCompanyCurrencies } from '../lib/currencies';
import { taxOptions } from '../lib/partyLabel';
import { postableOptions, useChartAccounts } from '../lib/accounts';
import { fmtUnits, toUnits } from '../lib/money';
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

const money = (s: string) => fmtUnits(toUnits(s));

/**
 * Bank: the account list on the left; on the right the selected account with
 * its register (every ledger line on the account, running balance, cleared
 * status, void) and the batch entry grid.
 */
export default function BankPage() {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const [accounts, setAccounts] = useState<BankAccount[]>([]);
  // ?account=<id> (from the global search) preselects a bank account.
  const [params] = useSearchParams();
  const wantedId = params.get('account') ?? '';
  const [selectedId, setSelectedId] = useState(wantedId);
  const [tab, setTab] = useState<'register' | 'add'>('register');
  const [register, setRegister] = useState<RegisterLine[]>([]);
  const [regLoading, setRegLoading] = useState(false);
  // Chart of accounts, for the counter-account picker.
  const chart = useChartAccounts(companyID);
  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);

  // new account form (collapsed until asked for)
  const [showNew, setShowNew] = useState(false);
  const [accName, setAccName] = useState('');
  const [accNo, setAccNo] = useState('');
  const cur = useCompanyCurrencies(companyID);
  const [accCur, setAccCur] = useState('');
  const [opening, setOpening] = useState('0.00');
  const [openingDate, setOpeningDate] = useState('');

  // edit selected account
  const [editing, setEditing] = useState(false);
  const [editName, setEditName] = useState('');
  const [editNo, setEditNo] = useState('');

  // new transaction batch grid
  const [txDate] = useState(() => todayStr());
  const [txLines, setTxLines] = useState<DraftTx[]>(() => [mkTx(todayStr())]);

  const [error, setError] = useState('');
  const [ok, setOk] = useState('');
  const [busy, setBusy] = useState(false);

  const fail = (e: unknown, fallback: string) => setError(e instanceof Error ? e.message : fallback);

  async function refresh() {
    try {
      const list = await listBankAccounts(companyID, true);
      setAccounts(list);
      // Default to the first active account, also when ?account= names an unknown one.
      if (list.length > 0 && !list.some((a) => a.id === selectedId)) {
        setSelectedId((list.find((a) => a.is_active) ?? list[0]).id);
      }
    } catch (e) {
      fail(e, t('common.loadFailed'));
    }
  }

  async function loadRegister(accountId: string) {
    setRegLoading(true);
    try {
      setRegister(await bankRegister(companyID, accountId));
    } catch (e) {
      setRegister([]);
      fail(e, t('common.loadFailed'));
    } finally {
      setRegLoading(false);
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
    setEditing(false);
    if (selectedId) loadRegister(selectedId);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId]);

  const selected = accounts.find((a) => a.id === selectedId);
  const active = accounts.filter((a) => a.is_active);
  const inactive = accounts.filter((a) => !a.is_active);

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault();
    setError(''); setOk('');
    setBusy(true);
    try {
      const acc = await createBankAccount(companyID, {
        name: accName, account_number: accNo, currency: accCur || cur.base, opening_balance: opening,
        opening_date: openingDate || undefined,
      });
      setAccName(''); setAccNo(''); setOpening('0.00'); setOpeningDate('');
      setShowNew(false);
      setOk(t('bank.addAccount') + ' ✓');
      await refresh();
      if (acc.id) setSelectedId(acc.id);
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function startEdit() {
    if (!selected) return;
    setEditName(selected.name);
    setEditNo(selected.account_number);
    setEditing(true);
  }

  async function handleSaveEdit(e: FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await updateBankAccount(companyID, selected.id, { name: editName, account_number: editNo });
      setEditing(false);
      setOk(t('bank.saved'));
      await refresh();
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function setActive(a: BankAccount, on: boolean) {
    if (!on && !window.confirm(t('bank.deactivateConfirm').replace('{name}', a.name))) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      if (on) await reactivateBankAccount(companyID, a.id);
      else await deactivateBankAccount(companyID, a.id);
      setOk(on ? t('bank.reactivated') : t('bank.deactivated'));
      if (!on) setTab('register');
      await refresh();
    } catch (err) {
      fail(err, t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function handleVoid(l: RegisterLine) {
    const label = `${l.date} ${l.memo || ''} ${money(toUnits(l.deposit) > 0n ? l.deposit : l.withdrawal)}`.trim();
    if (!window.confirm(t('bank.voidConfirm').replace('{tx}', label))) return;
    setError(''); setOk('');
    setBusy(true);
    try {
      await voidBankTransaction(companyID, l.tx_id);
      setOk(t('bank.voided'));
      await Promise.all([refresh(), loadRegister(selectedId)]);
    } catch (err) {
      fail(err, t('common.actionFailed'));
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
   * the visual grid: date, description, deposit, withdraw, counter, tax. A
   * value in the deposit column sets dir='in'; in the withdraw column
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
    const posted = new Set<number>();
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
        posted.add(l.id);
        done++;
      }
      setTxLines([mkTx(txDate)]);
      setOk(t('bank.post') + ' ✓ ' + t('bank.postedCount').replace('{n}', String(done)));
      setTab('register');
    } catch (err) {
      // Keep only the lines that did not post, so a retry cannot double-post.
      setTxLines((ls) => {
        const left = ls.filter((l) => !posted.has(l.id));
        return left.length > 0 ? left : [mkTx(txDate)];
      });
      const why = err instanceof Error ? err.message : '';
      setError(`${t('bank.postFailedPartial').replace('{n}', String(done))}${why ? `: ${why}` : ''}`);
    } finally {
      setBusy(false);
      if (done > 0) await Promise.all([refresh(), loadRegister(selectedId)]);
    }
  }

  // The counter account takes the bank account's currency: a base account,
  // or a foreign one in the same currency; never the bank account itself.
  const counterOptions = useMemo(() => postableOptions(
    chart.accounts.filter((a) => a.code !== selected?.gl_code),
    { currency: selected?.currency || cur.base, base: cur.base },
  ), [chart.accounts, selected?.gl_code, selected?.currency, cur.base]);

  function sourceLabel(l: RegisterLine): string {
    if (l.source === 'gl' || l.source === '') {
      if (l.entry_type === 'reversal') return t('journal.src.reversal');
      return t('journal.src.manual');
    }
    const key = MODULE_LABEL[l.source];
    return key ? t(key) : l.source;
  }

  const accountRow = (a: BankAccount) => (
    <button
      key={a.id}
      className={`bank-row ${a.id === selectedId ? 'active' : ''} ${a.is_active ? '' : 'inactive'}`}
      onClick={() => setSelectedId(a.id)}
      type="button"
    >
      <div>
        <strong>{a.name}</strong>
        <span className="muted">{[a.gl_code, a.account_number, a.currency].filter(Boolean).join(' · ')}</span>
      </div>
      <b>{money(a.balance)}</b>
    </button>
  );

  return (
    <div className="page">
      <main className="content bank-layout">
        {/* ── Left: accounts ─────────────────────────────────────────── */}
        <aside className="bank-side">
          <section className="card">
            <div className="list-head">
              <h2>{t('bank.account')}</h2>
              <button className="ghost small" type="button" onClick={() => setShowNew((v) => !v)}>
                {showNew ? t('common.cancel') : `+ ${t('bank.addAccount')}`}
              </button>
            </div>

            {showNew && (
              <form onSubmit={handleCreateAccount} className="bank-new">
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
                    <input value={opening} onChange={(e) => setOpening(e.target.value)} />
                  </label>
                </div>
                <label>
                  {t('bank.openingDate')}
                  <input type="date" value={openingDate} onChange={(e) => setOpeningDate(e.target.value)} />
                  <span className="muted small">{t('bank.openingDateHint')}</span>
                </label>
                <button className="primary" type="submit" disabled={busy}>{t('bank.addAccount')}</button>
              </form>
            )}

            {accounts.length === 0 && <p className="muted">{t('bank.empty')}</p>}
            {active.map(accountRow)}
            {inactive.length > 0 && (
              <details className="bank-inactive" open={inactive.some((a) => a.id === selectedId)}>
                <summary className="muted small">{t('bank.inactiveList').replace('{n}', String(inactive.length))}</summary>
                {inactive.map(accountRow)}
              </details>
            )}
          </section>
        </aside>

        {/* ── Right: the selected account ────────────────────────────── */}
        <section className="card bank-main">
          {!selected ? (
            <p className="muted">{t('bank.select')}</p>
          ) : (
            <>
              <div className="bank-head">
                {editing ? (
                  <form onSubmit={handleSaveEdit} className="form-row bank-edit">
                    <label className="grow">
                      {t('bank.name')}
                      <input value={editName} onChange={(e) => setEditName(e.target.value)} required autoFocus />
                    </label>
                    <label>
                      {t('bank.number')}
                      <input value={editNo} onChange={(e) => setEditNo(e.target.value)} />
                    </label>
                    <button className="primary" type="submit" disabled={busy}>{t('common.save')}</button>
                    <button className="ghost" type="button" onClick={() => setEditing(false)}>{t('common.cancel')}</button>
                  </form>
                ) : (
                  <div>
                    <h2>
                      {selected.name}{' '}
                      {!selected.is_active && <span className="badge-muted">{t('bank.inactive')}</span>}
                    </h2>
                    <span className="muted small">
                      {[`${t('bank.glAccount')} ${selected.gl_code}`, selected.account_number, selected.currency].filter(Boolean).join(' · ')}
                    </span>
                  </div>
                )}
                <div className="bank-balance">
                  <span className="muted small">{t('bank.balance')}</span>
                  <b>{money(selected.balance)} {selected.currency}</b>
                </div>
              </div>

              <div className="bank-actions">
                <div className="report-tabs">
                  <button type="button" className={`pill ${tab === 'register' ? 'active' : ''}`} onClick={() => setTab('register')}>
                    {t('bank.register')}
                  </button>
                  {selected.is_active && (
                    <button type="button" className={`pill ${tab === 'add' ? 'active' : ''}`} onClick={() => setTab('add')}>
                      {t('bank.addTx')}
                    </button>
                  )}
                  <Link to={`/c/${companyID}/reconcile?account=${encodeURIComponent(selected.id)}`} className="pill">
                    {t('nav.reconcile')} »
                  </Link>
                </div>
                {!editing && (
                  <div className="bank-acct-btns">
                    <button className="ghost small" type="button" onClick={startEdit} disabled={busy}>{t('bank.edit')}</button>
                    {selected.is_active ? (
                      <button className="ghost small" type="button" onClick={() => setActive(selected, false)} disabled={busy}>{t('bank.deactivate')}</button>
                    ) : (
                      <button className="ghost small" type="button" onClick={() => setActive(selected, true)} disabled={busy}>{t('bank.reactivate')}</button>
                    )}
                  </div>
                )}
              </div>

              <div className="admin-msgs">
                {error && <div className="error">{error}</div>}
                {ok && <div className="ok">{ok}</div>}
              </div>

              {tab === 'add' && selected.is_active ? (
                <form onSubmit={handlePostTx}>
                  <LineGrid
                    rows={txLines}
                    keyOf={(l) => String(l.id)}
                    onRemove={(idx) => setTxLines((ls) => (ls.length > 1 ? ls.filter((x) => x.id !== txLines[idx].id) : ls))}
                    onEnterNewLine={addTx}
                    onPasteGrid={pasteGrid}
                    onFillDown={fillDown}
                    cols={[
                      { title: t('bank.date'), width: 130, get: (l) => l.date, set: (l, v) => updateTx(l.id, { date: v }), kind: 'date' },
                      { title: t('bank.desc'), className: 'grow', get: (l) => l.desc, set: (l, v) => updateTx(l.id, { desc: v }), kind: 'text' },
                      {
                        title: t('bank.deposit'), className: 'num', width: 120,
                        get: (l) => (l.dir === 'in' ? l.amount : ''),
                        set: (l, v) => updateTx(l.id, { dir: 'in', amount: v }),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: t('bank.withdraw'), className: 'num', width: 120,
                        get: (l) => (l.dir === 'out' ? l.amount : ''),
                        set: (l, v) => updateTx(l.id, { dir: 'out', amount: v }),
                        kind: 'amount', placeholder: '0.00',
                      },
                      {
                        title: t('bank.counter'), width: 220,
                        get: (l) => l.counter,
                        render: (l) => (
                          <Combobox className="cell" arrowOpens={false} value={l.counter} onChange={(v) => updateTx(l.id, { counter: v })} options={counterOptions} noMatchText={t('search.noMatch')} placeholder={t('search.typeAcct')} />
                        ),
                      },
                      {
                        title: t('bank.taxCode'), width: 160,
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
                    <button className="primary" type="submit" disabled={busy}>
                      {busy ? t('ledger.posting') : t('bank.post')}
                    </button>
                  </div>
                </form>
              ) : (
                <>
                  <p className="muted small">{t('bank.registerHint')}</p>
                  <div className="bank-register-wrap">
                    <table className="report bank-register">
                      <thead>
                        <tr>
                          <th>{t('bank.date')}</th>
                          <th>{t('bank.entryNo')}</th>
                          <th>{t('journal.source')}</th>
                          <th>{t('bank.party')}</th>
                          <th>{t('bank.desc')}</th>
                          <th className="num">{t('bank.deposit')}</th>
                          <th className="num">{t('bank.withdraw')}</th>
                          <th className="num">{t('bank.balance')}</th>
                          <th title={t('bank.clearedHint')}>{t('bank.cleared')}</th>
                          <th />
                        </tr>
                      </thead>
                      <tbody>
                        {!regLoading && register.length === 0 && (
                          <tr><td colSpan={10} className="muted">{t('bank.noTx')}</td></tr>
                        )}
                        {register.map((l) => {
                          const dep = toUnits(l.deposit);
                          const wd = toUnits(l.withdrawal);
                          const isVoid = l.tx_status === 'void';
                          const canVoid = selected.is_active && l.tx_id && l.tx_status === 'posted' && l.cleared !== 'R';
                          return (
                            <tr key={l.line_id} className={isVoid ? 'voided' : ''}>
                              <td className="nowrap">{l.date}</td>
                              <td className="nowrap">{l.fiscal_year}-{l.entry_no}</td>
                              <td className="nowrap">
                                {sourceLabel(l)}
                                {l.source_id && l.source !== 'bank' && l.source !== 'gl' && <span className="muted"> {l.source_id}</span>}
                              </td>
                              <td>{l.party}</td>
                              <td>
                                {l.memo}
                                {isVoid && <span className="badge-muted"> {t('bank.void')}</span>}
                              </td>
                              <td className="num">{dep !== 0n ? fmtUnits(dep) : ''}</td>
                              <td className="num">{wd !== 0n ? fmtUnits(wd) : ''}</td>
                              <td className="num">{money(l.balance)}</td>
                              <td className="cleared-cell" title={l.cleared === 'R' ? t('bank.clearedR') : l.cleared === 'C' ? t('bank.clearedC') : ''}>
                                {l.cleared}
                              </td>
                              <td className="nowrap">
                                {canVoid && (
                                  <button className="link" type="button" disabled={busy} onClick={() => handleVoid(l)}>
                                    {t('bank.voidAction')}
                                  </button>
                                )}
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                </>
              )}
            </>
          )}
        </section>
      </main>
    </div>
  );
}
