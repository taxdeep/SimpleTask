import { fmtUnits } from './money.ts';
import type { Cell, Sheet, SheetRow } from './exportSheet';

/**
 * A report as a PDF file with real text, on Letter pages: the heading, the
 * table with its column titles on every page, and page numbers.
 *
 * Latin text uses Helvetica, one of the fonts every PDF reader has. For other
 * text (Chinese names) the characters used are embedded, drawn by the browser
 * in its own typeface, so the file looks the same everywhere; the text can
 * still be selected and searched.
 */

// Helvetica's character widths (1/1000 of the font size) for codes 32–126.
const REGULAR = [
  278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
  1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
  333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
];
const BOLD = [
  278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
  975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
  333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
];

// Punctuation the Windows Latin 1 encoding keeps at 0x80–0x9f, with widths.
const EXTRA: Record<string, [code: number, width: number]> = {
  '€': [0x80, 556], '…': [0x85, 1000], '‘': [0x91, 222], '’': [0x92, 222], '“': [0x93, 333], '”': [0x94, 333],
  '•': [0x95, 350], '–': [0x96, 556], '—': [0x97, 1000], '™': [0x99, 1000],
};

/** The character's code in Helvetica, or 0 when it needs the other font. */
function latinCode(ch: string): number {
  const c = ch.codePointAt(0)!;
  if ((c >= 32 && c <= 126) || (c >= 0xa0 && c <= 0xff)) return c;
  return EXTRA[ch]?.[0] ?? 0;
}

function charWidth(ch: string, bold: boolean): number {
  const c = latinCode(ch);
  if (!c) return 1000;
  if (EXTRA[ch]) return EXTRA[ch][1];
  const table = bold ? BOLD : REGULAR;
  if (c <= 126) return table[c - 32];
  if (c === 0xb7 || c === 0xa0) return 278;
  // An accented letter is as wide as the letter.
  const b = ch.normalize('NFD').charCodeAt(0);
  return b >= 32 && b <= 126 ? table[b - 32] : 556;
}

const EM = 96; // pixels per character of an embedded glyph: 768 dpi at 9 points
const CJK = '"Microsoft YaHei", "PingFang SC", "Hiragino Sans GB", "Noto Sans CJK SC", "Noto Sans SC", sans-serif';

/** The embedded characters of one file: fonts of up to 256 glyphs each. */
class Glyphs {
  private index = new Map<string, number>();
  private list: { ch: string; hex: string }[] = [];
  private ctx: CanvasRenderingContext2D | null = null;

  /** The font (0, 1, …) and code of a character, adding it when new. */
  code(ch: string, bold: boolean): [font: number, code: number] {
    const key = (bold ? 'b' : 'r') + ch;
    let i = this.index.get(key);
    if (i === undefined) {
      i = this.list.push({ ch, hex: this.bitmap(ch, bold) }) - 1;
      this.index.set(key, i);
    }
    return [i >> 8, i & 255];
  }

  /** The character as a one-bit picture, its baseline 20% above the bottom. */
  private bitmap(ch: string, bold: boolean): string {
    if (!this.ctx) {
      const canvas = document.createElement('canvas');
      canvas.width = canvas.height = EM;
      this.ctx = canvas.getContext('2d', { willReadFrequently: true });
    }
    const g = this.ctx;
    let hex = '';
    if (!g) return '00'.repeat((EM / 8) * EM);
    g.clearRect(0, 0, EM, EM);
    g.font = `${bold ? 'bold ' : ''}${EM * 0.96}px ${CJK}`;
    g.fillText(ch, EM * 0.02, EM * 0.8);
    const px = g.getImageData(0, 0, EM, EM).data;
    for (let i = 0; i < EM * EM; i += 8) {
      let b = 0;
      for (let k = 0; k < 8; k++) b = (b << 1) | (px[(i + k) * 4 + 3] > 127 ? 1 : 0);
      hex += b.toString(16).padStart(2, '0');
    }
    return hex;
  }

  /** The fonts as PDF objects, the first one numbered `first`. */
  objects(first: number): { refs: string; objects: string[] } {
    const objects: string[] = [];
    let refs = '';
    const add = (o: string) => first + objects.push(o) - 1;
    const stream = (s: string) => `<< /Length ${s.length} >>\nstream\n${s}\nendstream`;
    const hex2 = (v: number) => v.toString(16).padStart(2, '0');
    for (let f = 0; f * 256 < this.list.length; f++) {
      const part = this.list.slice(f * 256, f * 256 + 256);
      const procs = part.map((c, i) => `/g${i} ${add(stream(
        `1000 0 0 -200 1000 800 d1\n1000 0 0 1000 0 -200 cm\nBI /W ${EM} /H ${EM} /BPC 1 /IM true /D [1 0] /F /AHx\nID ${c.hex}>\nEI`))} 0 R`);
      const utf16 = (ch: string) => Array.from({ length: ch.length }, (_, i) => ch.charCodeAt(i).toString(16).padStart(4, '0')).join('');
      let map = '';
      for (let i = 0; i < part.length; i += 100) { // at most 100 lines to a block
        const block = part.slice(i, i + 100);
        map += `${block.length} beginbfchar\n${block.map((c, k) => `<${hex2(i + k)}> <${utf16(c.ch)}>`).join('\n')}\nendbfchar\n`;
      }
      const unicode = add(stream(`/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CMapName /Citus${f} def\n/CMapType 2 def\n1 begincodespacerange\n<00> <ff>\nendcodespacerange\n${map}endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend`));
      const font = add(`<< /Type /Font /Subtype /Type3 /FontBBox [0 -200 1000 800] /FontMatrix [0.001 0 0 0.001 0 0] /Resources << >> /FirstChar 0 /LastChar ${part.length - 1} /Widths [${part.map(() => 1000).join(' ')}] /Encoding << /Type /Encoding /Differences [0 ${part.map((_, i) => `/g${i}`).join(' ')}] >> /CharProcs << ${procs.join(' ')} >> /ToUnicode ${unicode} 0 R >>`);
      refs += ` /G${f} ${font} 0 R`;
    }
    return { refs, objects };
  }
}

// The file being made. Making one never waits, so there is only one at a time.
let glyphs = new Glyphs();

/** Start another file: call it before drawing the first page. */
export function newPdf() {
  glyphs = new Glyphs();
}

/** Width in points. */
export const pdfTextWidth = (s: string, size: number, bold = false) =>
  ([...s].reduce((n, ch) => n + charWidth(ch, bold), 0) * size) / 1000;

/** Break text into lines that fit: between words, or inside one that is too long. */
export function wrap(s: string, max: number, size: number, bold: boolean): string[] {
  max += 0.01; // a column is exactly as wide as its longest text
  if (pdfTextWidth(s, size, bold) <= max) return [s];
  const lines: string[] = [];
  let line = '';
  // Words with the spaces after them; CJK text may break at any character.
  for (const word of s.match(/[\u2e80-\uffef]|[^\s\u2e80-\uffef]+\s*|\s+/g) ?? []) {
    if (line && pdfTextWidth((line + word).trimEnd(), size, bold) > max) {
      lines.push(line.trimEnd());
      line = '';
    }
    if (pdfTextWidth(word.trimEnd(), size, bold) <= max) {
      line += word;
      continue;
    }
    for (const ch of word) {
      if (line && pdfTextWidth(line + ch, size, bold) > max) {
        lines.push(line);
        line = '';
      }
      line += ch;
    }
  }
  if (line.trim()) lines.push(line.trimEnd());
  return lines;
}

export const n2 = (v: number) => String(Math.round(v * 100) / 100);

/** Drawing operators for one line of text at x, y (from the bottom left). */
export function draw(s: string, x: number, y: number, size: number, bold: boolean, color = '0 g'): string {
  let out = `BT ${color} `;
  let at = x;
  const runs: { latin: boolean; text: string }[] = [];
  for (const ch of s) {
    const latin = latinCode(ch) > 0;
    if (runs.length && runs[runs.length - 1].latin === latin) runs[runs.length - 1].text += ch;
    else runs.push({ latin, text: ch });
  }
  for (const r of runs) {
    out += `1 0 0 1 ${n2(at)} ${n2(y)} Tm `;
    if (r.latin) {
      const codes = [...r.text].map((ch) => {
        const c = latinCode(ch);
        return c > 126 || c === 40 || c === 41 || c === 92 ? `\\${c.toString(8).padStart(3, '0')}` : String.fromCharCode(c);
      });
      out += `/${bold ? 'F2' : 'F1'} ${n2(size)} Tf (${codes.join('')}) Tj `;
    } else {
      for (const ch of r.text) {
        const [font, code] = glyphs.code(ch, bold);
        out += `/G${font} ${n2(size)} Tf <${code.toString(16).padStart(2, '0')}> Tj `;
      }
    }
    at += pdfTextWidth(r.text, size, bold);
  }
  return `${out}ET\n`;
}

const cellText = (c: Cell): string => {
  if (typeof c === 'string') return c.replace(/\s+/g, ' ');
  if ('money' in c) return fmtUnits(c.money);
  if ('pct' in c) return `${c.pct.toFixed(1)}%`;
  if ('int' in c) return String(c.int);
  return c.date;
};
const isNumber = (c: Cell | undefined) => typeof c === 'object' && ('money' in c || 'pct' in c || 'int' in c);

const MARGIN = 40;
const GAP = 12; // between columns
const INDENT = 12;

export interface PdfOptions {
  /** auto: portrait unless the table is too wide for it. */
  orientation?: 'auto' | 'portrait' | 'landscape';
  /** smart: readable text over as many pages as it takes; one: shrunk to one page. */
  scaling?: 'smart' | 'one';
  /** The company, report and period on every page, not only the first. */
  headings?: boolean;
}

export function toPdf(sheet: Sheet, opts: PdfOptions = {}): Uint8Array<ArrayBuffer> {
  newPdf();
  let size = 9;
  let out = render(sheet, opts, size);
  // Smaller until it fits; below 5 points it could not be read.
  while (opts.scaling === 'one' && out.pages.length > 1 && size > 5) {
    size -= 0.25;
    out = render(sheet, opts, size);
  }
  return build(out.pages, out.W, out.H, sheet.heading.slice(0, 2).reverse().join(' · '));
}

/** Lay the report out at a text size (or a smaller one, if it is too wide). */
function render(sheet: Sheet, opts: PdfOptions, size: number): { pages: string[]; W: number; H: number } {
  const cols = sheet.columns.length;
  const numeric = sheet.columns.map((_, i) => sheet.rows.some((r) => isNumber(r.cells[i])));

  // The width each column needs at 1 point.
  const need = sheet.columns.map((c) => pdfTextWidth(c, 1, true));
  for (const r of sheet.rows) {
    r.cells.forEach((c, i) => { need[i] = Math.max(need[i], pdfTextWidth(cellText(c), 1, !!r.bold)); });
  }
  const indents = Math.max(0, ...sheet.rows.map((r) => r.indent ?? 0)) * INDENT;

  // Portrait, else landscape, else a smaller size; text that still does not
  // fit wraps. Figures are never wrapped.
  const total = (size: number) => need.reduce((n, w) => n + w * size, 0) + GAP * (cols - 1) + indents;
  const landscape = opts.orientation === 'landscape' || (opts.orientation !== 'portrait' && total(size) > 612 - 2 * MARGIN);
  const [W, H] = landscape ? [792, 612] : [612, 792];
  const room = W - 2 * MARGIN;
  // Text columns may shrink to 90 points (or what they need) before the size does.
  const least = (s: number) => need.reduce((n, w, i) => n + (numeric[i] ? w * s : Math.min(w * s, 90)), 0) + GAP * (cols - 1);
  while (size > 4 && least(size) > room) size -= 0.5;

  const widths = need.map((w, i) => w * size + (i === 0 ? indents : 0));
  let over = widths.reduce((n, w) => n + w, 0) + GAP * (cols - 1) - room;
  while (over > 0.01) {
    // Take it from the widest text column, down to the next widest.
    const texts = widths.map((w, i) => ({ w, i })).filter((x) => !numeric[x.i]).sort((a, b) => b.w - a.w);
    if (!texts.length || texts[0].w <= 20) break;
    const cut = Math.min(over, Math.max(1, texts[0].w - (texts[1]?.w ?? 20)));
    widths[texts[0].i] -= cut;
    over -= cut;
  }
  // Room to spare goes to the first text column, so figures sit at the right.
  if (over < 0) widths[Math.max(0, numeric.indexOf(false))] -= over;
  const left = widths.map((_, i) => MARGIN + widths.slice(0, i).reduce((n, w) => n + w + GAP, 0));

  const lead = size * 1.3; // line height
  const pad = size * 0.35; // above and below a row's text
  const pages: string[] = [];
  let y = 0; // the top of the next row
  const add = (s: string) => { pages[pages.length - 1] += s; };
  const rule = (at: number, w: number, gray = 0) => add(`${gray} G ${w} w ${MARGIN} ${n2(at)} m ${W - MARGIN} ${n2(at)} l S\n`);

  const layout = (cells: Cell[], bold: boolean, indent: number) => cells.map((c, i) => {
    const max = widths[i] - (i === 0 ? indent : 0);
    return numeric[i] && typeof c !== 'string' ? [cellText(c)] : wrap(cellText(c), max, size, bold);
  });
  const row = (cells: Cell[], bold: boolean, indent = 0) => {
    const lines = layout(cells, bold, indent);
    lines.forEach((ls, i) => ls.forEach((s, k) => {
      const c = cells[i];
      const x = numeric[i] ? left[i] + widths[i] - pdfTextWidth(s, size, bold) : left[i] + (i === 0 ? indent : 0);
      const negative = typeof c === 'object' && 'money' in c && c.money < 0n;
      if (s) add(draw(s, x, y - pad - size * 0.8 - k * lead, size, bold, negative ? '0.71 0.14 0.09 rg' : '0 g'));
    }));
    y -= Math.max(1, ...lines.map((l) => l.length)) * lead + 2 * pad;
  };
  const height = (cells: Cell[], bold: boolean, indent: number) =>
    Math.max(1, ...layout(cells, bold, indent).map((l) => l.length)) * lead + 2 * pad;

  const page = () => {
    pages.push('');
    y = H - MARGIN;
    if (pages.length === 1 || opts.headings) {
      sheet.heading.forEach((h, i) => {
        const s = i === 0 ? 15 : 10.5;
        for (const l of wrap(h, room, s, i < 2)) {
          add(draw(l, (W - pdfTextWidth(l, s, i < 2)) / 2, y - s, s, i < 2, i > 1 ? '0.35 g' : '0 g'));
          y -= s * 1.45;
        }
      });
      y -= 12;
    }
    row(sheet.columns, true);
    rule(y, 0.8);
  };
  page();
  const tall = (r: SheetRow) => height(r.cells, !!r.bold, (r.indent ?? 0) * INDENT);
  // A section's title has no amounts; it stays with the line that follows.
  const isTitle = (r: SheetRow) => !!r.shade && r.cells.slice(1).every((c) => c === '');
  sheet.rows.forEach((r, i) => {
    let block = 0;
    for (let k = i; k < sheet.rows.length; k++) {
      block += tall(sheet.rows[k]);
      if (!isTitle(sheet.rows[k])) break;
    }
    const fresh = y - block < MARGIN + 14;
    if (fresh) page();
    if (r.shade) add(`0.93 g ${MARGIN} ${n2(y - tall(r))} ${n2(room)} ${n2(tall(r))} re f\n`);
    if (r.total && !fresh) rule(y, 0.5);
    row(r.cells, !!r.bold, (r.indent ?? 0) * INDENT);
  });
  const foot = sheet.heading.slice(0, 2).join(' · ');
  pages.forEach((_, i) => {
    const no = `${i + 1} / ${pages.length}`;
    pages[i] += draw(wrap(foot, room - 60, 7.5, false)[0] ?? '', MARGIN, MARGIN - 14, 7.5, false, '0.45 g')
      + draw(no, W - MARGIN - pdfTextWidth(no, 7.5), MARGIN - 14, 7.5, false, '0.45 g');
  });
  return { pages, W, H };
}

/** The PDF file around the pages' drawing operators. All of it is ASCII. */
export function build(pages: string[], W: number, H: number, title: string): Uint8Array<ArrayBuffer> {
  const utf16 = `<FEFF${Array.from({ length: title.length }, (_, i) => title.charCodeAt(i).toString(16).toUpperCase().padStart(4, '0')).join('')}>`;
  const FIRST = 6; // the first page's object number
  const embedded = glyphs.objects(FIRST + pages.length * 2);
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R /ViewerPreferences << /DisplayDocTitle true >> >>',
    `<< /Type /Pages /Count ${pages.length} /Kids [${pages.map((_, i) => `${FIRST + i * 2} 0 R`).join(' ')}] >>`,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>',
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>',
    `<< /Title ${utf16} /Producer (Citus) >>`,
    ...pages.flatMap((p, i) => [
      `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${W} ${H}] /Resources << /Font << /F1 3 0 R /F2 4 0 R${embedded.refs} >> >> /Contents ${FIRST + i * 2 + 1} 0 R >>`,
      `<< /Length ${p.length} >>\nstream\n${p}\nendstream`,
    ]),
    ...embedded.objects,
  ];
  let out = '%PDF-1.4\n';
  const at = objects.map((o, i) => {
    const start = out.length;
    out += `${i + 1} 0 obj\n${o}\nendobj\n`;
    return start;
  });
  const xref = out.length;
  out += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${at.map((o) => `${String(o).padStart(10, '0')} 00000 n \n`).join('')}`;
  out += `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R /Info 5 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return new TextEncoder().encode(out);
}
