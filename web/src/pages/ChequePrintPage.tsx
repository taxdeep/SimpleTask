import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, Printer } from 'lucide-react';
import { amountInWords } from '../lib/amountInWords';
import {
  DATE_FORMATS, dateParts, DEFAULT_SETUP, FIELDS, loadSetup, saveSetup, type DateFormat, type Move, type PrintSetup,
} from '../lib/chequePrint';
import { getChequePrint, type ChequePrint } from '../lib/cheques';
import { useLang, type TKey } from '../lib/i18n';
import { fmtUnits, plainUnits, toUnits } from '../lib/money';
import { usePageTitle } from '../lib/pageTitle';
import { Checkbox, Select } from '../ui';
import ActionError from '../components/ActionError';

/** Rows a stub has room for. */
const STUB_ROWS = 10;
const amt = (s: string) => fmtUnits(toUnits(s));

/**
 * Print a cheque on voucher paper, as QuickBooks does: a letter page with the
 * cheque on top and two stubs below, one for the payee and one to keep. The
 * paper already has the bank's details and the MICR line on it.
 */
export default function ChequePrintPage() {
  const { companyID = '' } = useParams();
  const [params] = useSearchParams();
  const { t } = useLang();
  const source = params.get('source') === 'ap' ? 'ap' : 'bank';
  const doc = params.get('doc') ?? '';
  const [c, setC] = useState<ChequePrint | null>(null);
  const [setup, setSetup] = useState<PrintSetup>(DEFAULT_SETUP);
  const [sample, setSample] = useState(false);
  const [move, setMove] = useState<Move>('all');
  const [error, setError] = useState('');
  usePageTitle(c ? `${t('chq.one')} ${c.number}` : t('chq.print'), c?.company);

  useEffect(() => {
    let live = true;
    setC(null);
    setError('');
    getChequePrint(companyID, source, doc)
      .then((x) => {
        if (!live) return;
        setC(x);
        setSetup(loadSetup(companyID, x.account));
      })
      .catch((e) => live && setError(e instanceof Error ? e.message : t('common.loadFailed')));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companyID, source, doc]);

  function change(p: Partial<PrintSetup>) {
    if (!c) return;
    const next = { ...setup, ...p };
    setSetup(next);
    saveSetup(companyID, c.account, next);
  }
  const [dx, dy] = setup.moved[move] ?? [0, 0];
  function nudge(axis: 0 | 1, v: string) {
    const n = Math.max(-60, Math.min(60, Number(v) || 0));
    change({ moved: { ...setup.moved, [move]: axis === 0 ? [n, dy] : [dx, n] } });
  }

  const back = source === 'ap' ? `/c/${companyID}/ap/payments/${doc}` : `/c/${companyID}/cheques/${doc}`;
  const isVoid = c?.status === 'void';
  return (
    <div className="page">
      {/* The sheet is placed to the paper's edges, so the browser must not add margins or a header. */}
      <style>{'@page { size: letter portrait; margin: 0; }'}</style>
      <main className="content chq-print">
        <header className="page-head no-print">
          <Link className="ghost back-link" to={back}><ArrowLeft size={14} /> {t(source === 'ap' ? 'ap.one.payments' : 'chq.one')}</Link>
          <h1>{t('chq.print')}</h1>
          <div className="grow" />
          <button className="primary act" type="button" disabled={!c || isVoid} onClick={() => window.print()}><Printer size={14} /> {t('report.print')}</button>
        </header>
        <ActionError text={error} className="no-print" />
        {!c && !error && <p className="muted">{t('common.loading')}</p>}
        {isVoid && <div className="error no-print" role="alert">{t('chq.isVoid')}</div>}
        {c && !isVoid && (
          <div className="chq-print-body">
            <aside className="card chq-setup no-print">
              <Checkbox checked={sample} onChange={setSample} label={t('chq.sample')} />
              <p className="muted small">{t('chq.sampleHint')}</p>
              <label className="fld"><span>{t('chq.dateFormat')}</span>
                <Select value={setup.dateFormat} onChange={(v) => change({ dateFormat: v as DateFormat })} ariaLabel={t('chq.dateFormat')}
                  options={DATE_FORMATS.map((f) => ({ value: f, label: `${f} · ${dateParts(c.date, f).map(([, v]) => v).join(' ')}` }))} />
              </label>
              <h3>{t('chq.alsoPrint')}</h3>
              <Checkbox checked={setup.company} onChange={(v) => change({ company: v })} label={t('chq.withCompany')} />
              <Checkbox checked={setup.number} onChange={(v) => change({ number: v })} label={t('cheque.number')} />
              <Checkbox checked={setup.dateMarks} onChange={(v) => change({ dateMarks: v })} label={t('chq.withDateMarks')} />
              <h3>{t('chq.align')}</h3>
              <label className="fld"><span>{t('chq.move')}</span>
                <Select value={move} onChange={(v) => setMove(v as Move)} ariaLabel={t('chq.move')}
                  options={(['all', ...FIELDS] as Move[]).map((f) => ({ value: f, label: `${t(`chq.f.${f}` as TKey)}${(setup.moved[f] ?? [0, 0]).some(Boolean) ? ' •' : ''}` }))} />
              </label>
              <div className="chq-nudge">
                <label className="fld"><span>{t('chq.right')}</span>
                  <input type="number" step="0.5" value={dx} onChange={(e) => nudge(0, e.target.value)} aria-label={t('chq.right')} /></label>
                <label className="fld"><span>{t('chq.down')}</span>
                  <input type="number" step="0.5" value={dy} onChange={(e) => nudge(1, e.target.value)} aria-label={t('chq.down')} /></label>
              </div>
              <button className="ghost" type="button" disabled={Object.values(setup.moved).every((x) => !x.some(Boolean))} onClick={() => change({ moved: {} })}>{t('chq.resetAlign')}</button>
              <p className="muted small">{t('chq.printHint')}</p>
            </aside>
            <Sheet c={c} setup={setup} sample={sample} />
          </div>
        )}
      </main>
    </div>
  );
}

/** The page itself: always in English, as Canadian cheques are read. */
function Sheet({ c, setup, sample }: { c: ChequePrint; setup: PrintSetup; sample: boolean }) {
  const shift = (f: Move): CSSProperties => {
    const [x, y] = setup.moved[f] ?? [0, 0];
    return x || y ? { transform: `translate(${x}mm, ${y}mm)` } : {};
  };
  const field = (f: Move | 'company' | 'number', body: ReactNode, label = '') => (
    <div className={`cq cq-${f}`} style={f === 'company' || f === 'number' ? undefined : shift(f)}>
      {label && <span className="cq-guide">{label}</span>}{body}
    </div>
  );
  const parts = dateParts(c.date, setup.dateFormat);
  const digits = (marks: boolean) => (
    <span className={marks ? 'cq-marks' : 'cq-digits'}>
      {parts.map(([k, v]) => <span key={k}>{[...v].map((d, i) => <i key={i}>{marks ? k : d}</i>)}</span>)}
    </span>
  );
  return (
    <div className={`chq-sheet${sample ? ' sample' : ''}`} lang="en">
      <div className="chq-moved" style={shift('all')}>
        <section className="chq-face">
          {setup.company && field('company', <><b>{c.company}</b>{'\n'}{c.company_address}</>)}
          {setup.number && field('number', c.number)}
          {field('date', <>{digits(false)}{setup.dateMarks && digits(true)}</>, 'DATE')}
          {field('payee', c.payee, 'PAY TO THE ORDER OF')}
          {/* Asterisks only in front of an amount (Standard 006). */}
          {field('amount', `**${amt(c.amount)}`, '$')}
          {field('words', `***${amountInWords(c.amount)}`, `DOLLARS${c.currency === 'CAD' ? '' : ` (${c.currency})`}`)}
          {field('address', c.payee_address ? `${c.payee}\n${c.payee_address}` : '', 'ADDRESS')}
          {field('memo', c.memo, 'MEMO')}
          <div className="cq cq-sign"><span className="cq-guide">SIGNATURE</span></div>
          <div className="cq cq-void cq-guide">SAMPLE — NOT A CHEQUE</div>
        </section>
        <Stub c={c} />
        <Stub c={c} />
      </div>
    </div>
  );
}

function Stub({ c }: { c: ChequePrint }) {
  const bills = c.source === 'ap';
  // Part of a payment that no bill took.
  const rest = bills ? toUnits(c.amount) - c.items.reduce((s, x) => s + toUnits(x.amount), 0n) : 0n;
  const items = rest > 0n
    ? [...c.items, { date: '', reference: 'On account', description: '', original: '', amount: plainUnits(rest) }] : c.items;
  const shown = items.length > STUB_ROWS ? items.slice(0, STUB_ROWS - 1) : items;
  const more = items.slice(shown.length);
  return (
    <section className="chq-stub">
      <header>
        <b>{c.company}</b>
        <span>Cheque {c.number}</span>
        <span>{c.date}</span>
      </header>
      <p>Paid to <b>{c.payee}</b></p>
      <table>
        <thead>
          {bills
            ? <tr><th>Bill date</th><th>Bill no.</th><th>Description</th><th className="num">Bill total</th><th className="num">Paid</th></tr>
            : <tr><th>Account</th><th>Description</th><th className="num">Amount</th></tr>}
        </thead>
        <tbody>
          {shown.map((x, i) => (
            <tr key={i}>
              {bills && <td>{x.date}</td>}
              <td>{x.reference}</td><td className="desc">{x.description}</td>
              {bills && <td className="num">{x.original && amt(x.original)}</td>}
              <td className="num">{amt(x.amount)}</td>
            </tr>
          ))}
          {more.length > 0 && (
            <tr><td colSpan={bills ? 4 : 2}>{more.length} more</td><td className="num">{fmtUnits(more.reduce((s, x) => s + toUnits(x.amount), 0n))}</td></tr>
          )}
        </tbody>
      </table>
      <footer>
        <span>{c.account} {c.account_name}{c.memo && ` · ${c.memo}`}</span>
        <b>{amt(c.amount)} {c.currency}</b>
      </footer>
    </section>
  );
}
