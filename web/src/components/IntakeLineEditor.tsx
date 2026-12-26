import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { Trash2 } from 'lucide-react';
import { useLang, type TKey } from '../lib/i18n';
import { lineChoices, type IntakeLine, type IntakeSettle, type LineChoices, type LineEdit } from '../lib/intake';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { confirm, DatePicker } from '../ui';
import Combobox, { type ComboOption } from './Combobox';

const SHOWN = 30;
const abs = (u: bigint) => (u < 0n ? -u : u);
const min = (a: bigint, b: bigint) => (a < b ? a : b);

export interface LineEditorProps {
  companyID: string;
  line: IntakeLine;
  accounts: ComboOption[];
  taxes: ComboOption[];
  /** Customers for money in, vendors for money out. */
  parties: ComboOption[];
  busy: boolean;
  onEdit: (e: LineEdit) => void;
  onDelete: () => void;
  onClose: () => void;
}

/** Money of a line written without its sign: 50.00 of a purchase means 50.00 spent. */
function useSign(line: IntakeLine) {
  const out = toUnits(line.amount) < 0n;
  return { total: abs(toUnits(line.amount)), signed: (u: bigint) => plainUnits(out ? -u : u), plain: (s: string) => (out ? -toUnits(s) : toUnits(s)) };
}

function Splits({ line, accounts, taxes, busy, onEdit }: LineEditorProps) {
  const { t } = useLang();
  const { total, signed, plain } = useSign(line);
  const blank = { account: '', amount: '', tax_code: '', memo: '' };
  const [rows, setRows] = useState(() => {
    const s = (line.splits ?? []).map((x) => ({ ...x, amount: plainUnits(plain(x.amount)) }));
    return s.length > 0 ? s : [{ ...blank, account: line.account_code, tax_code: line.tax_code, amount: plainUnits(total) }, blank];
  });
  const set = (i: number, v: Partial<typeof blank>) => setRows((r) => r.map((x, n) => (n === i ? { ...x, ...v } : x)));
  const left = total - rows.reduce((s, r) => s + toUnits(r.amount), 0n);
  const used = rows.filter((r) => r.account || toUnits(r.amount) !== 0n);
  return (
    <div className="ik-part">
      <table className="ik-splits">
        <thead>
          <tr><th>{t('ledger.account')}</th><th>{t('doc.tax')}</th><th className="num">{t('intake.amount')}</th><th>{t('ledger.memo')}</th><th /></tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              <td><Combobox value={r.account} options={accounts} placeholder={t('intake.pickAccount')} ariaLabel={`${t('ledger.account')} ${i + 1}`} onChange={(v) => set(i, { account: v })} /></td>
              <td><Combobox value={r.tax_code} options={taxes} emptyLabel={t('intake.noTax')} placeholder={t('intake.noTax')} ariaLabel={`${t('doc.tax')} ${i + 1}`} onChange={(v) => set(i, { tax_code: v })} /></td>
              <td><input className="num" inputMode="decimal" value={r.amount} aria-label={`${t('intake.amount')} ${i + 1}`}
                onFocus={() => { if (!r.amount && left > 0n) set(i, { amount: plainUnits(left) }); }}
                onChange={(e) => set(i, { amount: e.target.value })} /></td>
              <td><input value={r.memo} aria-label={`${t('ledger.memo')} ${i + 1}`} onChange={(e) => set(i, { memo: e.target.value })} /></td>
              <td><button type="button" className="ghost" aria-label={t('intake.discard')} onClick={() => setRows((x) => x.filter((_, n) => n !== i))}><Trash2 size={14} /></button></td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="ik-buttons">
        <button type="button" onClick={() => setRows((r) => [...r, blank])}>{t('intake.addSplit')}</button>
        <span className={left === 0n ? 'muted' : 'ar-late'}>{t('intake.left')} {fmtUnits(left)}</span>
        <div className="grow" />
        {(line.splits ?? []).length > 0 && (
          <button type="button" disabled={busy} onClick={() => onEdit({ splits: [], account_code: rows[0]?.account ?? '', tax_code: rows[0]?.tax_code ?? '' })}>{t('intake.unsplit')}</button>
        )}
        <button type="button" className="primary" disabled={busy || left !== 0n || used.length === 0 || used.some((r) => !r.account || toUnits(r.amount) === 0n)}
          onClick={() => onEdit({ splits: used.map((r) => ({ ...r, amount: signed(toUnits(r.amount)) })) })}>{t('intake.apply')}</button>
      </div>
    </div>
  );
}

/** Which invoices or bills the money settles, or whose account it goes on. */
function Documents({ companyID, line, parties, busy, onEdit }: LineEditorProps) {
  const { t } = useLang();
  const { total } = useSign(line);
  const [choices, setChoices] = useState<LineChoices | null>(null);
  const [failed, setFailed] = useState('');
  const [find, setFind] = useState('');
  const [picked, setPicked] = useState<IntakeSettle[]>(line.settle ?? []);
  const [party, setParty] = useState(line.party_id);
  useEffect(() => {
    let live = true;
    lineChoices(companyID, line.id).then((c) => live && setChoices(c)).catch((e) => live && setFailed(e instanceof Error ? e.message : String(e)));
    return () => { live = false; };
  }, [companyID, line.id]);

  const of = (id: string) => picked.find((p) => p.doc_id === id);
  const left = total - picked.reduce((s, p) => s + toUnits(p.amount), 0n);
  const list = useMemo(() => {
    const q = find.trim().toLowerCase();
    const amount = q.replace(/,/g, '');
    return (choices?.docs ?? [])
      .filter((d) => !q || [d.number, d.ref, d.party].some((x) => x.toLowerCase().includes(q)) || plainUnits(toUnits(d.balance)).startsWith(amount))
      // Those chosen stay in sight, then those of the same party.
      .sort((a, b) => Number(!!of(b.id)) - Number(!!of(a.id)) || Number(b.party_id === party) - Number(a.party_id === party));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [choices, find, party, picked.length]);

  function toggle(d: LineChoices['docs'][number]) {
    if (of(d.id)) {
      setPicked((p) => p.filter((x) => x.doc_id !== d.id));
      return;
    }
    // Another party: start over with this document.
    const keep = d.party_id === party ? picked : [];
    const rest = total - keep.reduce((s, p) => s + toUnits(p.amount), 0n);
    setPicked([...keep, { doc_id: d.id, number: d.number, amount: plainUnits(rest > 0n ? min(rest, toUnits(d.balance)) : toUnits(d.balance)) }]);
    setParty(d.party_id);
  }

  return (
    <div className="ik-part">
      {failed && <div className="error">{failed}</div>}
      <div className="ik-buttons">
        <input type="search" value={find} placeholder={t('intake.findDocs')} aria-label={t('intake.findDocs')} onChange={(e) => setFind(e.target.value)} />
        <span className="muted small">{t('intake.oneParty')}</span>
      </div>
      {choices && list.length === 0 && <p className="muted small">{t('intake.noDocs')}</p>}
      {list.length > 0 && (
        <div className="ik-choices">
          <table className="report">
            <tbody>
              {list.slice(0, SHOWN).map((d) => {
                const p = of(d.id);
                return (
                  <tr key={d.id}>
                    <td className="ar-check"><input type="checkbox" checked={!!p} aria-label={`${d.number} ${d.party}`} onChange={() => toggle(d)} /></td>
                    <td className="nowrap">{d.date}</td>
                    <td>{d.number}{d.ref && <span className="muted"> · {d.ref}</span>}</td>
                    <td>{d.party}</td>
                    <td className="num">{fmtUnits(toUnits(d.balance))}</td>
                    <td className="num ik-apply">{p && (
                      <input className="num" inputMode="decimal" value={p.amount} aria-label={`${t('intake.amount')} ${d.number}`}
                        onChange={(e) => setPicked((x) => x.map((y) => (y.doc_id === d.id ? { ...y, amount: e.target.value } : y)))} />
                    )}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {list.length > SHOWN && <p className="muted small">{t('intake.moreDocs').replace('{n}', String(list.length - SHOWN))}</p>}
      <div className="ik-buttons">
        <span className="muted">{t('intake.onAccount')}</span>
        <div className="ik-party"><Combobox value={party} options={parties} placeholder={t('je.contact')} ariaLabel={t('je.contact')} onChange={(v) => { setParty(v); if (v !== party) setPicked([]); }} /></div>
        <div className="grow" />
        <span className={left < 0n ? 'ar-late' : 'muted'}>{t('intake.left')} {fmtUnits(left)}</span>
        <button type="button" className="primary" disabled={busy || !party || left < 0n || picked.some((p) => toUnits(p.amount) <= 0n)}
          onClick={() => onEdit({ party_id: party, settle: picked })}>{t('intake.apply')}</button>
      </div>
    </div>
  );
}

/** Which receipts held in undeposited funds a deposit is made of. */
function Receipts({ companyID, line, busy, onEdit }: LineEditorProps) {
  const { t } = useLang();
  const { total } = useSign(line);
  const [choices, setChoices] = useState<LineChoices | null>(null);
  const [picked, setPicked] = useState<string[]>(line.receipt_lines ?? []);
  useEffect(() => {
    let live = true;
    lineChoices(companyID, line.id).then((c) => live && setChoices(c)).catch(() => live && setChoices({ docs: [], receipts: [] }));
    return () => { live = false; };
  }, [companyID, line.id]);
  const list = choices?.receipts ?? [];
  const left = total - list.filter((r) => picked.includes(r.line_id)).reduce((s, r) => s + toUnits(r.amount), 0n);
  return (
    <div className="ik-part">
      {choices && list.length === 0 && <p className="muted small">{t('intake.noReceipts')}</p>}
      <div className="ik-choices">
        <table className="report">
          <tbody>
            {list.map((r) => (
              <tr key={r.line_id}>
                <td className="ar-check"><input type="checkbox" checked={picked.includes(r.line_id)} aria-label={`${r.date} ${r.party} ${r.amount}`}
                  onChange={() => setPicked((p) => (p.includes(r.line_id) ? p.filter((x) => x !== r.line_id) : [...p, r.line_id]))} /></td>
                <td className="nowrap">{r.date}</td><td>{r.party}</td><td>{r.memo}</td><td className="num">{fmtUnits(toUnits(r.amount))}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="ik-buttons">
        <div className="grow" />
        <span className={left === 0n ? 'muted' : 'ar-late'}>{t('intake.left')} {fmtUnits(left)}</span>
        <button type="button" className="primary" disabled={busy || picked.length === 0 || left !== 0n} onClick={() => onEdit({ receipt_lines: picked })}>{t('intake.apply')}</button>
      </div>
    </div>
  );
}

/** Everything that can be changed about one line, shown under its row. */
export default function IntakeLineEditor(p: LineEditorProps) {
  const { line, busy, onEdit, onDelete, onClose } = p;
  const { t } = useLang();
  const [date, setDate] = useState(line.date);
  const [description, setDescription] = useState(line.description);
  const [amount, setAmount] = useState(plainUnits(toUnits(line.amount)));
  const [split, setSplit] = useState((line.splits ?? []).length > 0);
  const known = line.status === 'existing' || line.status === 'duplicate';
  const changed = date !== line.date || description !== line.description || toUnits(amount) !== toUnits(line.amount);
  function apply(e: FormEvent) {
    e.preventDefault();
    onEdit({ date, description, amount });
  }
  // A key so that a part starts over from what the server made of the change.
  const key = JSON.stringify([line.action, line.amount, line.splits, line.settle, line.party_id, line.receipt_lines]);
  return (
    <div className="ik-editor" onKeyDown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) onClose(); }}>
      <form className="ik-read" onSubmit={apply}>
        <label>{t('intake.date')}<DatePicker value={date} onChange={setDate} ariaLabel={t('intake.date')} /></label>
        <label className="grow">{t('intake.desc')}<input value={description} maxLength={200} onChange={(e) => setDescription(e.target.value)} /></label>
        <label>{t('intake.amount')}<input className="num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} /></label>
        <button type="submit" disabled={busy || !changed}>{t('intake.apply')}</button>
      </form>
      {line.status === 'pending' && (
        <>
          {line.action === 'entry' && (split
            ? <Splits key={key} {...p} />
            : <button type="button" className="link" onClick={() => setSplit(true)}>{t('intake.split')}</button>)}
          {(line.action === 'receipt' || line.action === 'payment') && <Documents key={key} {...p} />}
          {line.action === 'deposit' && <Receipts key={key} {...p} />}
        </>
      )}
      <div className="ik-buttons ik-foot">
        {line.status === 'skipped'
          ? <button type="button" disabled={busy} onClick={() => onEdit({ skip: false })}>{t('intake.unskip')}</button>
          : <button type="button" disabled={busy} onClick={() => onEdit({ skip: true })}>{t('intake.skip')}</button>}
        {known && !line.force_new && <button type="button" disabled={busy} onClick={() => onEdit({ force_new: true })}>{t('intake.forceNew')}</button>}
        {line.force_new && <button type="button" disabled={busy} onClick={() => onEdit({ force_new: false })}>{t('intake.notNew')}</button>}
        {line.edited && <button type="button" disabled={busy} onClick={() => onEdit({ reset: true })}>{t('intake.reset')}</button>}
        <button type="button" className="ghost danger" disabled={busy} onClick={async () => {
          if (await confirm({ title: t('intake.delLineAsk'), body: t('intake.delLineBody'), confirmLabel: t('intake.delLine' as TKey), danger: true })) onDelete();
        }}>{t('intake.delLine')}</button>
        <div className="grow" />
        <button type="button" className="ghost" onClick={onClose}>{t('intake.close')}</button>
      </div>
    </div>
  );
}
