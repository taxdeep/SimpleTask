import { useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { currencyRate, listTaxCodes, postEntry, trialBalance } from '../lib/api';
import type { TaxCode } from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useFiscalYear } from '../lib/useFiscalYear';
import { useLang } from '../lib/i18n';
import type { BalanceRow } from '../lib/types';
import LineGrid, { fmtAmount, parseAmount } from '../components/LineGrid';
import Combobox from '../components/Combobox';
import JournalList from '../components/JournalList';
import { useCompanyCurrencies } from '../lib/currencies';
import { accountOptions, taxOptions } from '../lib/partyLabel';
import { postableOptions, useChartAccounts } from '../lib/accounts';

/** One editable journal line. Amounts are strings (ADR D2: never JS numbers).
 *  Currency and rate belong to the entry header, not to the line. */
interface DraftLine {
  id: number;
  account: string;
  debit: string;
  credit: string;
  /** Tax code the line reports under (a tax account line of a sales tax return). */
  tax: string;
}

let nextLineId = 1;

/** Entry types a user may post by hand (the server refuses the others). */
type ManualEntryType = 'normal' | 'adjusting' | 'opening';

/** Editable fields in visual column order (paste and fill-down use it). */
const FIELDS = ['account', 'debit', 'credit', 'tax'] as const;

function mkLine(): DraftLine {
  return { id: nextLineId++, account: '', debit: '', credit: '', tax: '' };
}

/**
 * LedgerPage — the manual journal entry screen.
 *
 * Layout mirrors QuickBooks / Sage: a compact header row (date, memo, type,
 * currency and — for a foreign currency — the exchange rate) above a dense
 * Excel-style line grid, with a footer bar showing live debit / credit totals
 * and the balance state next to the post button. Every line is in the
 * header's currency, as in QuickBooks.
 */
export default function LedgerPage(_props: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { year } = useFiscalYear(companyID);
  const cur = useCompanyCurrencies(companyID);

  const [rows, setRows] = useState<BalanceRow[]>([]);
  const [date, setDate] = useState(() => todayStr());
  const [memo, setMemo] = useState('');
  const [currency, setCurrency] = useState('');
  const [rate, setRate] = useState('1');
  const [rateNote, setRateNote] = useState('');
  const [entryType, setEntryType] = useState<ManualEntryType>('normal');
  const [lines, setLines] = useState<DraftLine[]>(() => [mkLine(), mkLine()]);
  const [error, setError] = useState('');
  // A failed load shows in the page's error area instead of an empty list (A-22).
  const loadFailed = (e: unknown) => setError(e instanceof Error ? e.message : t('common.loadFailed'));
  const [okMsg, setOkMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [journalKey, setJournalKey] = useState(0);

  // Every account, for the journal list's filter.
  const accounts = useMemo(() => accountOptions(rows), [rows]);
  const chart = useChartAccounts(companyID);

  const base = cur.base;
  const entryCur = currency || base;
  const foreign = entryCur !== base;
  // What a line may post to: active, postable, not AR / AP control, and in a
  // currency that takes the entry's (a foreign account only its own).
  const lineAccounts = useMemo(() => postableOptions(chart.accounts, { currency: entryCur, base }), [chart.accounts, entryCur, base]);

  /** Base-currency amount of a line amount: amount × rate rounded to cents,
   *  the rule the server applies (it recomputes and is authoritative). */
  function toBase(amount: string): number {
    const a = parseAmount(amount);
    if (!foreign) return a;
    return Math.round(a * parseAmount(rate) * 100) / 100;
  }

  // Totals: in the entry currency for the grid footer, in the base currency
  // for the balance check (an entry must balance there).
  const totals = useMemo(() => {
    let d = 0, c = 0, bd = 0, bc = 0;
    for (const l of lines) {
      d += parseAmount(l.debit);
      c += parseAmount(l.credit);
      bd += toBase(l.debit);
      bc += toBase(l.credit);
    }
    return { debit: d, credit: c, baseDebit: bd, baseCredit: bc, balanced: Math.abs(bd - bc) < 0.005 };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lines, rate, foreign]);

  // A message about the entry goes stale as soon as the entry changes.
  useEffect(() => {
    setError('');
  }, [lines, date, entryCur, rate, entryType]);

  // Prefill the rate of a foreign entry from the rate table (the previous
  // day's close, as documents use); the user may override it.
  useEffect(() => {
    setRateNote('');
    if (!foreign) {
      setRate('1');
      return;
    }
    let live = true;
    currencyRate(companyID, entryCur, date)
      .then((r) => live && setRate(r.rate))
      .catch(() => {
        if (!live) return;
        setRate('');
        setRateNote(t('ledger.rateMissing'));
      });
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, entryCur, date, foreign]);

  useEffect(() => {
    trialBalance(companyID, year).then((x) => setRows(x ?? [])).catch((e) => setError(String(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(loadFailed);
  }, [companyID]);

  function update(id: number, patch: Partial<DraftLine>) {
    setLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  }

  function addLine() {
    setLines((ls) => [...ls, mkLine()]);
  }

  function removeLine(id: number) {
    setLines((ls) => (ls.length > 1 ? ls.filter((l) => l.id !== id) : ls));
  }

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Columns map in visual
   * order to the editable fields: account, debit, credit, tax. The grid is
   * grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setLines((ls) => {
      const need = startRow + data.length;
      const next = ls.slice();
      while (next.length < need) next.push(mkLine());
      data.forEach((rowVals, i) => {
        const at = startRow + i;
        if (!next[at]) return;
        const patch: Partial<DraftLine> = {};
        FIELDS.forEach((f, c) => {
          if (rowVals[c] !== undefined) patch[f] = rowVals[c].trim();
        });
        next[at] = { ...next[at], ...patch };
      });
      return next;
    });
  }

  /** Fill handle: copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    const field = FIELDS[col];
    if (!field) return;
    setLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkLine());
      for (let i = startRow + 1; i <= endRow; i++) {
        next[i] = { ...next[i], [field]: value };
      }
      return next;
    });
  }

  async function handlePost() {
    setError('');
    setOkMsg('');
    if (lines.some((l) => !l.account)) {
      setError(t('ledger.errAccount'));
      return;
    }
    if (foreign && !(parseAmount(rate) > 0)) {
      setError(t('ledger.errRate'));
      return;
    }
    if (!totals.balanced) {
      setError(t('ledger.errUnbalanced'));
      return;
    }
    setBusy(true);
    try {
      const lineRate = foreign ? rate.replace(/,/g, '') : '1';
      const req = {
        entry_date: date,
        entry_type: entryType,
        memo,
        idempotency_key: `web:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
        lines: lines.map((l) => ({
          account_code: l.account,
          debit: l.debit.replace(/,/g, '') || '0',
          credit: l.credit.replace(/,/g, '') || '0',
          // Informational: the server recomputes base amounts from the rate.
          base_debit: String(toBase(l.debit)),
          base_credit: String(toBase(l.credit)),
          currency: entryCur,
          rate: lineRate,
          tax_code_id: l.tax || undefined,
        })),
      };
      const res = await postEntry(companyID, req);
      setLines([mkLine(), mkLine()]);
      setMemo('');
      setEntryType('normal');
      setOkMsg(t('ledger.postedNo').replace('{no}', String(res.entry_no)));
      setJournalKey((k) => k + 1);
      await trialBalance(companyID, year).then(setRows).catch(loadFailed);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('common.postFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content ledger-grid">
        <section className="card entry-card" data-create="journal">
          <div className="entry-head">
            <div className="fld">
              <span>{t('ledger.date')}</span>
              <input type="date" value={date} onChange={(e) => setDate(e.target.value)} className="w-120" />
            </div>
            <div className="fld grow">
              <span>{t('ledger.memo')}</span>
              <input value={memo} onChange={(e) => setMemo(e.target.value)} placeholder={t('ledger.memoPh')} />
            </div>
            <div className="fld">
              <span>{t('ledger.entryType')}</span>
              <select value={entryType} onChange={(e) => setEntryType(e.target.value as ManualEntryType)} className="w-80"
                title={t('ledger.entryTypeHint')}>
                <option value="normal">{t('ledger.type.normal')}</option>
                <option value="adjusting">{t('ledger.type.adjusting')}</option>
                <option value="opening">{t('ledger.type.opening')}</option>
              </select>
            </div>
            <div className="fld">
              <span>{t('ledger.currency')}</span>
              <select value={entryCur} onChange={(e) => setCurrency(e.target.value)} className="w-80"
                disabled={cur.codes.length <= 1} title={cur.codes.length <= 1 ? t('chart.currencyEnableHint') : undefined}>
                {cur.codes.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </div>
            {foreign && (
              <div className="fld">
                <span>{t('ledger.rate')}</span>
                <input value={rate} onChange={(e) => setRate(e.target.value)} className="w-120 num" inputMode="decimal"
                  title={t('ledger.rateHint').replace('{cur}', entryCur).replace('{base}', base).replace('{rate}', rate || '?')} />
              </div>
            )}
          </div>
          {foreign && (
            <div className="muted small entry-rate-note">
              {rateNote || t('ledger.rateHint').replace('{cur}', entryCur).replace('{base}', base).replace('{rate}', rate || '?')}
            </div>
          )}

          <LineGrid
            rows={lines}
            keyOf={(l) => String(l.id)}
            onRemove={(idx) => removeLine(lines[idx].id)}
            onEnterNewLine={addLine}
            onPasteGrid={pasteGrid}
            onFillDown={fillDown}
            cols={[
              {
                title: t('ledger.account'),
                width: 260,
                get: (l) => l.account,
                render: (l) => (
                  <Combobox
                    className="cell"
                    arrowOpens={false}
                    value={l.account}
                    onChange={(v) => update(l.id, { account: v })}
                    options={lineAccounts}
                    placeholder={t('search.typeAcct')}
                    noMatchText={t('search.noMatch')}
                  />
                ),
              },
              {
                title: t('ledger.debit'),
                className: 'num',
                width: 120,
                get: (l) => l.debit,
                set: (l, v) => update(l.id, { debit: v }),
                kind: 'amount',
                placeholder: '0.00',
              },
              {
                title: t('ledger.credit'),
                className: 'num',
                width: 120,
                get: (l) => l.credit,
                set: (l, v) => update(l.id, { credit: v }),
                kind: 'amount',
                placeholder: '0.00',
              },
              {
                title: t('doc.tax'),
                width: 150,
                get: (l) => l.tax,
                render: (l) => (
                  <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => update(l.id, { tax: v })} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                ),
              },
            ]}
            footer={(col) => {
              if (col.title === t('ledger.debit')) return fmtAmount(totals.debit);
              if (col.title === t('ledger.credit')) return fmtAmount(totals.credit);
              if (col.title === t('ledger.account')) return `${t('common.total')} (${entryCur})`;
              return null;
            }}
          />

          <div className="entry-actions">
            <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
            <span className="muted small">{t('common.pasteHint')}</span>
            <div className="totals">
              <span className="lbl">{base}</span>
              <span className="lbl">{t('ledger.debitShort')}</span>
              <b>{fmtAmount(totals.baseDebit)}</b>
              <span className="lbl">{t('ledger.creditShort')}</span>
              <b>{fmtAmount(totals.baseCredit)}</b>
              <span className={totals.balanced ? 'ok' : 'bad'}>
                {totals.balanced ? `✓ ${t('ledger.balance')}` : `✗ ${t('ledger.unbalanced')}`}
              </span>
            </div>
            <button className="primary" onClick={handlePost} disabled={busy}>
              {busy ? t('ledger.posting') : t('ledger.post')}
            </button>
          </div>

          {error && <div className="error">{error}</div>}
          {okMsg && <div className="ok">{okMsg}</div>}
        </section>

        <section className="card">
          <h2>{t('ledger.report')}</h2>
          <ReportTable title={t('ledger.trial')} rows={rows} t={t} />
        </section>

        <section className="card span-all">
          <h2>{t('ledger.journal')}</h2>
          <JournalList
            companyID={companyID}
            year={year}
            accounts={accounts}
            refreshKey={journalKey}
            onReversed={() => trialBalance(companyID, year).then(setRows).catch(loadFailed)}
          />
        </section>
      </main>
    </div>
  );
}

function ReportTable({
  title,
  rows,
  t,
}: {
  title: string;
  rows: BalanceRow[];
  t: (k: any) => string;
}) {
  return (
    <div>
      <h3>{title}</h3>
      <table className="report">
        <thead>
          <tr>
            <th>{t('ledger.account')}</th>
            <th>{t('doc.name')}</th>
            <th className="num">{t('ledger.debit')}</th>
            <th className="num">{t('ledger.credit')}</th>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 && (
            <tr><td colSpan={4} className="muted">{t('doc.empty')}</td></tr>
          )}
          {rows.map((r) => (
            <tr key={r.AccountCode || `computed:${r.Computed}`}>
              <td>{r.AccountCode}</td>
              <td>{r.Computed ? t(`report.computed.${r.Computed}`) : r.AccountName}</td>
              <td className="num">{r.Debit}</td>
              <td className="num">{r.Credit}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
