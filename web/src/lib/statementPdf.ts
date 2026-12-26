import type { TKey } from './i18n';
import { fmtUnits, toUnits } from './money.ts';
import { build, draw, n2, newPdf, pdfTextWidth, wrap } from './pdf.ts';

/** A customer's statement as the server works it out; amounts are strings. */
export interface CustomerStatement {
  party: { id: string; name: string; contact_name: string; address: string };
  from: string;
  to: string;
  /** One per currency, the customer's own first; at least one. */
  sections: StatementSection[];
}

type Kind = 'invoice' | 'credit' | 'payment';

export interface StatementSection {
  currency: string;
  opening_balance: string;
  debit: string;
  credit: string;
  closing_balance: string;
  lines: { kind: Kind; number: string; date: string; due_date: string; reference: string; debit: string; credit: string; balance: string }[];
  /** What is open on the last day; payments and credits not applied are negative. */
  open_items: { kind: Kind; number: string; date: string; due_date: string; reference: string; total: string; balance: string; days_overdue: number }[];
  aging: Record<'current' | 'd1_30' | 'd31_60' | 'd61_90' | 'd90_plus' | 'unapplied', string>;
}

export interface StatementBalance {
  id: string;
  name: string;
  balances: { currency: string; balance: string }[];
}

export interface StatementOptions {
  company: { name: string; address: string; taxID: string };
  /** activity: every transaction of the period; open: what is not paid yet. */
  type: 'activity' | 'open';
  note: string;
  /** The texts, in the language of the statement. */
  t: (key: TKey) => string;
}

// A Letter page, in points.
const W = 612;
const H = 792;
const M = 42;
const ROOM = W - 2 * M;
const BOTTOM = M + 18; // above the page number
const SIZE = 9;
const LEAD = 12;
const GAP = 10;
const GRAY = '0.4 g';
const DATE_W = pdfTextWidth('2026-12-30', SIZE);

interface Col {
  title: string;
  num?: boolean;
  /** At least this wide; the widest column of text takes what is left over. */
  width: number;
  flex?: boolean;
}

/** Statements as one PDF file. Each customer's starts on a page of its own, numbered from 1. */
export function statementsPdf(list: CustomerStatement[], o: StatementOptions): Uint8Array<ArrayBuffer> {
  newPdf();
  const title = [o.t('cst.one'), list.length === 1 ? list[0].party.name : '', o.company.name].filter(Boolean).join(' · ');
  return build(list.flatMap((s) => statementPages(s, o)), W, H, title);
}

const money = (s: string) => fmtUnits(toUnits(s));
/** Nothing instead of 0.00. */
const orBlank = (s: string) => (toUnits(s) === 0n ? '' : money(s));
const linesOf = (s: string) => s.split(/\r?\n/).map((x) => x.trim()).filter(Boolean);

function statementPages(s: CustomerStatement, o: StatementOptions): string[] {
  const { t } = o;
  const pages: string[] = [];
  let y = 0; // the top of what comes next
  const put = (op: string) => { pages[pages.length - 1] += op; };
  const text = (v: string, x: number, size = SIZE, bold = false, color?: string) => put(draw(v, x, y - size * 0.8, size, bold, color));
  const right = (v: string, edge: number, size = SIZE, bold = false, color?: string) => text(v, edge - pdfTextWidth(v, size, bold), size, bold, color);
  const rule = (w: number, gray = 0, from = M, to = W - M) => put(`${gray} G ${w} w ${n2(from)} ${n2(y)} m ${n2(to)} ${n2(y)} l S\n`);
  const kind = (k: Kind) => t(k === 'credit' ? 'cst.doc.creditNote' : `cst.doc.${k}`);
  const span = o.type === 'activity' ? t('cst.doc.period').replace('{from}', s.from).replace('{to}', s.to) : t('cst.doc.asOf').replace('{to}', s.to);

  /** Later pages say whose statement they are of. */
  function nextPage() {
    pages.push('');
    y = H - M;
    const what = `${t('cst.one')} · ${span}`;
    text(wrap(`${o.company.name} · ${s.party.name}`, ROOM - pdfTextWidth(what, SIZE) - GAP, SIZE, true)[0] ?? '', M, SIZE, true);
    right(what, W - M, SIZE, false, GRAY);
    y -= 24;
  }

  // ── Heading: us on the left, the document on the right ──
  pages.push('');
  y = H - M;
  const top = y;
  for (const l of wrap(o.company.name, ROOM * 0.6, 14, true)) { text(l, M, 14, true); y -= 18; }
  for (const l of linesOf(o.company.address)) for (const x of wrap(l, ROOM * 0.55, SIZE, false)) { text(x, M, SIZE, false, GRAY); y -= LEAD; }
  if (o.company.taxID) { text(`${t('cst.doc.taxID')} ${o.company.taxID}`, M, SIZE, false, GRAY); y -= LEAD; }
  const left = y;
  y = top;
  right(t('cst.doc.title'), W - M, 18, true); y -= 24;
  right(span, W - M, 10); y -= 14;
  y = Math.min(left, y) - 10;
  rule(0.8);
  y -= 16;

  // ── The customer, and what is owed ──
  const block = y;
  text(t('cst.doc.to'), M, 8, true, GRAY); y -= 13;
  for (const l of wrap(s.party.name, ROOM * 0.55, 11, true)) { text(l, M, 11, true); y -= 14; }
  for (const l of [s.party.contact_name, ...linesOf(s.party.address)]) {
    if (l) for (const x of wrap(l, ROOM * 0.55, SIZE, false)) { text(x, M); y -= LEAD; }
  }
  const after = y;
  y = block;
  for (const x of s.sections) {
    const credit = toUnits(x.closing_balance) < 0n;
    right(t(credit ? 'cst.doc.credit' : 'cst.doc.due'), W - M, 8, true, GRAY); y -= 13;
    right(`${x.currency} ${money(credit ? x.closing_balance.replace('-', '') : x.closing_balance)}`, W - M, 14, true); y -= 21;
  }
  y = Math.min(after, y) - 12;

  /** A table that goes on over as many pages as it takes, with its titles on each. */
  function table(cols: Col[], rows: { cells: string[]; bold?: boolean; line?: boolean }[]) {
    const widths = cols.map((c, i) => (c.flex ? 0 : Math.max(c.width, pdfTextWidth(c.title, SIZE, true), ...(c.num ? rows.map((r) => pdfTextWidth(r.cells[i], SIZE, !!r.bold)) : []))));
    widths[cols.findIndex((c) => c.flex)] = Math.max(60, ROOM - GAP * (cols.length - 1) - widths.reduce((n, w) => n + w, 0));
    const at = widths.map((_, i) => M + widths.slice(0, i).reduce((n, w) => n + w + GAP, 0));
    const lay = (cells: string[], bold: boolean) => cells.map((c, i) => (cols[i].num ? [c] : wrap(c, widths[i], SIZE, bold)));
    const row = (laid: string[][], bold: boolean) => {
      const from = y;
      laid.forEach((ls, i) => {
        y = from - 4;
        for (const l of ls) {
          if (l) (cols[i].num ? right(l, at[i] + widths[i], SIZE, bold) : text(l, at[i], SIZE, bold));
          y -= LEAD;
        }
      });
      y = from - Math.max(...laid.map((l) => l.length)) * LEAD - 6;
    };
    const head = () => { row(lay(cols.map((c) => c.title), true), true); rule(0.8); };
    if (y - 5 * LEAD < BOTTOM) nextPage();
    head();
    rows.forEach((r, i) => {
      const laid = lay(r.cells, !!r.bold);
      // The last row, a total, never stands alone on a page.
      const need = (Math.max(...laid.map((l) => l.length)) * LEAD + 6) + (i === rows.length - 2 ? LEAD + 6 : 0);
      if (y - need < BOTTOM) { nextPage(); head(); }
      if (r.line) rule(0.8);
      row(laid, !!r.bold);
      if (!r.line && i < rows.length - 1) rule(0.3, 0.85);
    });
  }

  for (const x of s.sections) {
    if (s.sections.length > 1) {
      if (y - 7 * LEAD < BOTTOM) nextPage();
      text(x.currency, M, 11, true);
      y -= 16;
    }
    const details = (l: { kind: Kind; reference: string }, due = '') =>
      [[kind(l.kind), l.reference].filter(Boolean).join(' · '), due && t('cst.doc.dueOn').replace('{d}', due)].filter(Boolean).join(', ');
    if (o.type === 'activity') {
      table([
        { title: t('cst.doc.date'), width: DATE_W }, { title: t('cst.doc.number'), width: 84 }, { title: t('cst.doc.details'), width: 0, flex: true },
        { title: t('cst.doc.charges'), width: 62, num: true }, { title: t('cst.doc.payments'), width: 62, num: true }, { title: t('cst.doc.balance'), width: 66, num: true },
      ], [
        { cells: [s.from, '', t('cst.doc.opening'), '', '', money(x.opening_balance)] },
        ...(x.lines.length ? x.lines.map((l) => ({ cells: [l.date, l.number, details(l, l.due_date), orBlank(l.debit), orBlank(l.credit), money(l.balance)] }))
          : [{ cells: ['', '', t('cst.doc.noActivity'), '', '', ''] }]),
        { cells: [s.to, '', t('cst.doc.closing'), money(x.debit), money(x.credit), money(x.closing_balance)], bold: true, line: true },
      ]);
    } else {
      table([
        { title: t('cst.doc.date'), width: DATE_W }, { title: t('cst.doc.number'), width: 84 }, { title: t('cst.doc.details'), width: 0, flex: true },
        { title: t('cst.doc.dueDate'), width: DATE_W }, { title: t('cst.doc.late'), width: 40, num: true },
        { title: t('cst.doc.amount'), width: 62, num: true }, { title: t('cst.doc.open'), width: 66, num: true },
      ], [
        ...(x.open_items.length ? x.open_items.map((l) => ({ cells: [l.date, l.number, details(l), l.due_date, l.days_overdue ? String(l.days_overdue) : '', money(l.total), money(l.balance)] }))
          : [{ cells: ['', '', t('cst.doc.noOpen'), '', '', '', ''] }]),
        { cells: ['', '', t('cst.doc.total'), '', '', '', money(x.closing_balance)], bold: true, line: true },
      ]);
    }

    // ── Aging: a row of boxes, never split over two pages ──
    if (y - 5 * LEAD < BOTTOM) nextPage();
    y -= 10;
    text(t('cst.doc.aging').replace('{to}', s.to), M, 8, true, GRAY);
    y -= 13;
    const cells: [string, string][] = [
      ...(['current', 'd1_30', 'd31_60', 'd61_90', 'd90_plus'] as const).map((b): [string, string] => [t(`aging.${b}`), money(x.aging[b])]),
      ...(toUnits(x.aging.unapplied) !== 0n ? [[t('aging.unapplied'), money(x.aging.unapplied)] as [string, string]] : []),
      [`${t('aging.total')} ${x.currency}`, money(x.closing_balance)],
    ];
    const w = ROOM / cells.length;
    put(`0.95 g ${M} ${n2(y - 32)} ${n2(ROOM)} 32 re f\n`);
    const box = y;
    cells.forEach(([label, v], i) => {
      const last = i === cells.length - 1;
      y = box - 5;
      right(label, M + w * (i + 1) - 6, 8, last, GRAY);
      y = box - 17;
      right(v, M + w * (i + 1) - 6, SIZE, last);
    });
    y = box - 50;
  }

  // ── Our note ──
  const note = o.note.trim() ? o.note.trim().split(/\r?\n/).flatMap((l) => (l.trim() ? wrap(l.trimEnd(), ROOM, SIZE, false) : [''])) : [];
  if (note.length && y - Math.min(note.length, 4) * LEAD < BOTTOM) nextPage();
  for (const l of note) {
    if (y - LEAD < BOTTOM) nextPage();
    if (l) text(l, M);
    y -= LEAD;
  }

  return pages.map((p, i) => {
    const no = t('cst.doc.page').replace('{i}', String(i + 1)).replace('{n}', String(pages.length));
    return p + draw(no, W - M - pdfTextWidth(no, 8), M - 6, 8, false, GRAY);
  });
}
