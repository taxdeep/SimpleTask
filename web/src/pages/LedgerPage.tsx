import { useEffect, useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { listTaxCodes, myCompanies, postEntry, trialBalance } from '../lib/api';
import type { TaxCode } from '../lib/api';
import { todayStr } from '../lib/fiscalYear';
import { useFiscalYear } from '../lib/useFiscalYear';
import { useLang } from '../lib/i18n';
import type { BalanceRow } from '../lib/types';
import LineGrid, { fmtAmount } from '../components/LineGrid';
import Combobox from '../components/Combobox';
import JournalList from '../components/JournalList';
import { currencyOptions, normCurrency } from '../lib/currencies';
import { accountOptions, taxOptions } from '../lib/partyLabel';

/** One editable journal line. Amounts are strings (ADR D2: never JS numbers). */
interface DraftLine {
  id: number;
  account: string;
  debit: string;
  credit: string;
  currency: string;
  rate: string;
  /** Tax code the line reports under (a tax account line of a sales tax return). */
  tax: string;
}

let nextLineId = 1;

/** Entry types a user may post by hand (the server refuses the others). */
type ManualEntryType = 'normal' | 'adjusting' | 'opening';

/**
 * Base-currency amount of a line amount, for the balance preview: a line in
 * the base currency counts as is; a foreign one is amount × rate rounded to
 * cents. The server recomputes it the same way and is authoritative.
 */
function toBase(amount: string, l: DraftLine, base: string): number {
  const a = parseFloat(amount || '0') || 0;
  if (!l.currency || l.currency.toUpperCase() === base) return a;
  const r = parseFloat(l.rate || '0') || 0;
  return Math.round(a * r * 100) / 100;
}

function mkLine(currency: string): DraftLine {
  return { id: nextLineId++, account: '', debit: '', credit: '', currency, rate: '1', tax: '' };
}

/**
 * LedgerPage — the manual journal entry screen.
 *
 * Layout mirrors QuickBooks / Sage: a compact header row (date, memo) above a
 * dense Excel-style line grid, with a fixed footer bar showing live debit /
 * credit totals and the balance state next to the post button.
 */
export default function LedgerPage(_props: { userId?: string }) {
  const { companyID = '' } = useParams();
  const { t } = useLang();
  const { year } = useFiscalYear(companyID);

  const [rows, setRows] = useState<BalanceRow[]>([]);
  const [date, setDate] = useState(() => todayStr());
  const [memo, setMemo] = useState('');
  const [currency, setCurrency] = useState('CAD');
  const [baseCurrency, setBaseCurrency] = useState('CAD');
  const [entryType, setEntryType] = useState<ManualEntryType>('normal');
  const [lines, setLines] = useState<DraftLine[]>(() => [mkLine('CAD'), mkLine('CAD')]);
  const [error, setError] = useState('');
  const [okMsg, setOkMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [journalKey, setJournalKey] = useState(0);

  const accounts = useMemo(() => accountOptions(rows), [rows]);

  // Totals are in the base currency: an entry must balance there.
  const totals = useMemo(() => {
    let d = 0;
    let c = 0;
    for (const l of lines) {
      d += toBase(l.debit, l, baseCurrency);
      c += toBase(l.credit, l, baseCurrency);
    }
    const foreign = lines.some((l) => l.currency && l.currency.toUpperCase() !== baseCurrency);
    return { debit: d, credit: c, balanced: Math.abs(d - c) < 0.005, foreign };
  }, [lines, baseCurrency]);

  // The company's base currency: the default for new lines.
  useEffect(() => {
    myCompanies()
      .then((r) => {
        const base = (r.companies ?? []).find((x) => x.ID === companyID)?.BaseCurrency;
        if (!base) return;
        setBaseCurrency(base);
        setCurrency(base);
        // Re-default lines nothing has been typed into yet.
        setLines((ls) => ls.map((l) => (!l.account && !l.debit && !l.credit ? { ...l, currency: base, rate: '1' } : l)));
      })
      .catch(() => {});
  }, [companyID]);

  useEffect(() => {
    trialBalance(companyID, year).then((x) => setRows(x ?? [])).catch((e) => setError(String(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, year]);

  const [taxCodes, setTaxCodes] = useState<TaxCode[]>([]);
  const taxOpts = useMemo(() => taxOptions(taxCodes), [taxCodes]);
  useEffect(() => {
    listTaxCodes(companyID).then((x) => setTaxCodes(x ?? [])).catch(() => {});
  }, [companyID]);

  function update(id: number, patch: Partial<DraftLine>) {
    setLines((ls) => ls.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  }

  function addLine() {
    setLines((ls) => [...ls, mkLine(ls[0]?.currency || currency)]);
  }

  function removeLine(id: number) {
    setLines((ls) => (ls.length > 1 ? ls.filter((l) => l.id !== id) : ls));
  }

  /**
   * Paste a clipboard grid (TSV) anchored at `startRow`. Columns map in visual
   * order to the editable fields: account, debit, credit, currency, rate. The
   * grid is grown so every pasted row lands on its own line.
   */
  function pasteGrid(startRow: number, data: string[][]) {
    setLines((ls) => {
      const need = startRow + data.length;
      const next = ls.slice();
      while (next.length < need) next.push(mkLine(next[0]?.currency || currency));
      data.forEach((rowVals, i) => {
        const target = next[startRow + i];
        if (!target) return;
        // Column order: 0 account, 1 debit, 2 credit, 3 currency, 4 rate.
        if (rowVals[0] !== undefined) target.account = rowVals[0].trim();
        if (rowVals[1] !== undefined) target.debit = rowVals[1].trim();
        if (rowVals[2] !== undefined) target.credit = rowVals[2].trim();
        if (rowVals[3] !== undefined) target.currency = rowVals[3].trim() || target.currency;
        if (rowVals[4] !== undefined) target.rate = rowVals[4].trim() || '1';
        if (rowVals[5] !== undefined) target.tax = rowVals[5].trim();
      });
      return next;
    });
  }

  /** Fill handle: copy `value` into the same column from startRow+1..endRow.
   *  Rows beyond the current grid are appended (drag down to add many lines). */
  function fillDown(startRow: number, col: number, value: string, endRow: number) {
    const field = ['account', 'debit', 'credit', 'currency', 'rate', 'tax'][col];
    if (!field) return;
    setLines((ls) => {
      const next = ls.slice();
      while (next.length <= endRow) next.push(mkLine(next[0]?.currency || currency));
      for (let i = startRow + 1; i <= endRow; i++) {
        next[i] = { ...next[i], [field]: value };
      }
      return next;
    });
  }

  async function handlePost() {
    setError('');
    setOkMsg('');
    if (!totals.balanced) {
      setError(totals.foreign
        ? `借贷不平衡：按汇率折算成本位币（${baseCurrency}）后，借方合计与贷方合计必须相等`
        : '借贷不平衡：借方合计与贷方合计必须相等');
      return;
    }
    if (lines.some((l) => l.currency && l.currency.toUpperCase() !== baseCurrency && !(parseFloat(l.rate) > 0))) {
      setError('外币行必须填写大于 0 的汇率');
      return;
    }
    if (lines.some((l) => !l.account)) {
      setError('每行都必须选择科目');
      return;
    }
    setBusy(true);
    try {
      const req = {
        entry_date: date,
        entry_type: entryType,
        memo,
        idempotency_key: `web:${Date.now()}:${Math.random().toString(36).slice(2, 8)}`,
        lines: lines.map((l) => ({
          account_code: l.account,
          debit: l.debit || '0',
          credit: l.credit || '0',
          // Informational: the server recomputes base amounts from the rate.
          base_debit: String(toBase(l.debit, l, baseCurrency)),
          base_credit: String(toBase(l.credit, l, baseCurrency)),
          currency: l.currency,
          rate: l.rate || '1',
          tax_code_id: l.tax || undefined,
        })),
      };
      const res = await postEntry(companyID, req);
      setOkMsg(`过账成功 · 凭证号 #${res.entry_no}`);
      setLines([mkLine(currency), mkLine(currency)]);
      setMemo('');
      setEntryType('normal');
      setJournalKey((k) => k + 1);
      await trialBalance(companyID, year).then(setRows).catch(() => {});
    } catch (e) {
      setError(e instanceof Error ? e.message : '过账失败');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <main className="content ledger-grid">
        <section className="card entry-card">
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
              <Combobox value={currency} onChange={(x) => setCurrency(normCurrency(x))} options={currencyOptions} freeText className="w-80" />
            </div>
          </div>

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
                width: 220,
                get: (l) => l.account,
                render: (l) => (
                  <Combobox
                    className="cell"
                    arrowOpens={false}
                    value={l.account}
                    onChange={(v) => update(l.id, { account: v })}
                    options={accounts}
                    placeholder={t('search.typeAcct')}
                    noMatchText={t('search.noMatch')}
                  />
                ),
              },
              {
                title: t('ledger.debit'),
                className: 'num',
                width: 110,
                get: (l) => l.debit,
                set: (l, v) => update(l.id, { debit: v }),
                kind: 'amount',
                placeholder: '0.00',
              },
              {
                title: t('ledger.credit'),
                className: 'num',
                width: 110,
                get: (l) => l.credit,
                set: (l, v) => update(l.id, { credit: v }),
                kind: 'amount',
                placeholder: '0.00',
              },
              {
                title: t('ledger.currency'),
                width: 68,
                get: (l) => l.currency,
                set: (l, v) => update(l.id, { currency: v }),
                kind: 'text',
              },
              {
                title: t('ledger.rate'),
                className: 'num',
                width: 60,
                get: (l) => l.rate,
                set: (l, v) => update(l.id, { rate: v }),
                kind: 'amount',
              },
              {
                title: t('doc.tax'),
                width: 130,
                get: (l) => l.tax,
                render: (l) => (
                  <Combobox className="cell" arrowOpens={false} value={l.tax} onChange={(v) => update(l.id, { tax: v })} options={taxOpts} noMatchText={t('search.noMatch')} emptyLabel={t('doc.noTax')} placeholder={t('doc.noTax')} />
                ),
              },
            ]}
            footer={(col) => {
              if (col.title === t('ledger.debit')) return fmtAmount(totals.debit);
              if (col.title === t('ledger.credit')) return fmtAmount(totals.credit);
              if (col.title === t('ledger.account')) return '合计';
              return null;
            }}
          />

          <div className="entry-actions">
            <button className="ghost" onClick={addLine}>+ {t('ledger.addLine')}</button>
            <span className="muted small">可从 Excel 直接粘贴多行 · 拖单元格右下角小方块向下可批量填充</span>
            <div className="totals">
              {totals.foreign && <span className="lbl">{baseCurrency}</span>}
              <span className="lbl">借</span>
              <b>{fmtAmount(totals.debit)}</b>
              <span className="lbl">贷</span>
              <b>{fmtAmount(totals.credit)}</b>
              <span className={totals.balanced ? 'ok' : 'bad'}>
                {totals.balanced ? '✓ 平衡' : '✗ 不平衡'}
              </span>
            </div>
            <button className="primary" onClick={handlePost} disabled={busy}>
              {busy ? '过账中…' : '过账'}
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
            onReversed={() => trialBalance(companyID, year).then(setRows).catch(() => {})}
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
