import { plainUnits } from './money.ts';
import { toPdf, type PdfOptions } from './pdf.ts';

/** A cell: text, an amount, a percentage (12.5 = 12.5%), a whole number or a day. */
export type Cell = string | { money: bigint } | { pct: number } | { int: number } | { date: string };

export interface SheetRow {
  cells: Cell[];
  bold?: boolean;
  /** A section's title or a result line: shaded in the PDF. */
  shade?: boolean;
  /** A total: a line above the amounts. */
  total?: boolean;
  /** Indentation of the first cell. */
  indent?: number;
}

/** A report to export: heading lines, column titles and rows. */
export interface Sheet {
  /** Company, report and period, on top of the report (not in the CSV). */
  heading: string[];
  columns: string[];
  rows: SheetRow[];
}

export type ExportFormat = 'xlsx' | 'pdf' | 'csv';

/** Build the report as a file and hand it to the browser to save. */
export function exportSheet(sheet: Sheet, name: string, format: ExportFormat, pdf?: PdfOptions) {
  const file = `${safeName(name)}.${format}`;
  if (format === 'csv') save(file, new Blob([toCsv(sheet)], { type: 'text/csv;charset=utf-8' }));
  else if (format === 'pdf') save(file, new Blob([toPdf(sheet, pdf)], { type: 'application/pdf' }));
  else {
    save(file, new Blob([toXlsx(sheet)], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    }));
  }
}

/** A file name without the characters Windows refuses. */
export const safeName = (name: string) => name.replace(/[\\/:*?"<>|]/g, '_');

/** Hand a file to the browser to save. */
export function save(filename: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

const text = (c: Cell): string => {
  if (typeof c === 'string') return c;
  if ('money' in c) return plainUnits(c.money);
  if ('pct' in c) return `${c.pct.toFixed(1)}%`;
  if ('int' in c) return String(c.int);
  return c.date;
};

/**
 * Text that a spreadsheet would run as a formula gets an apostrophe in front:
 * names and memos may come from outside. Phone numbers (+1 416 …) stay.
 */
const inert = (s: string) => (/^[=@\t\r]|^[+-](?![\d\s().-]*$)/.test(s) ? `'${s}` : s);

/** CSV that Excel opens correctly: a UTF-8 BOM, plain amounts, names indented with spaces. */
export function toCsv(sheet: Sheet): string {
  const esc = (s: string) => (/[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s);
  const lines = [
    sheet.columns,
    ...sheet.rows.map((r) => r.cells.map((c, i) => (i === 0 ? '  '.repeat(r.indent ?? 0) : '') + (typeof c === 'string' ? inert(c) : text(c)))),
  ];
  return '\ufeff' + lines.map((l) => l.map(esc).join(',')).join('\r\n') + '\r\n';
}

// ── Excel workbook ──────────────────────────────────────────────────────────
// A .xlsx file is a ZIP of XML parts. One sheet with amounts as numbers, a few
// formats and column widths needs so little of it that it is written here.

const xml = (s: string) =>
  s
    // Characters XML 1.0 does not allow.
    // eslint-disable-next-line no-control-regex
    .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g, '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

const colName = (i: number): string => (i >= 26 ? colName(Math.floor(i / 26) - 1) : '') + String.fromCharCode(65 + (i % 26));

/** Excel's day number (1900 date system) of a YYYY-MM-DD day. */
const serial = (day: string) => Math.round(Date.UTC(+day.slice(0, 4), +day.slice(5, 7) - 1, +day.slice(8, 10)) / 86400000) + 25569;

/** Display width: CJK characters take two columns. */
const width = (s: string) => [...s].reduce((n, ch) => n + (ch.charCodeAt(0) > 0x2e7f ? 2 : 1), 0);

const NUM_FMT = { text: 0, money: 164, pct: 165, date: 166 } as const;
type Fmt = keyof typeof NUM_FMT;

export function toXlsx(sheet: Sheet): Uint8Array<ArrayBuffer> {
  // Cell formats, collected as they are used. Fonts: 0 normal, 1 bold, 2 title.
  const xfs: string[] = [];
  const style = (fmt: Fmt, o: { font?: 0 | 1 | 2; border?: 0 | 1 | 2; indent?: number; right?: boolean } = {}) => {
    const align = o.indent ? `<alignment horizontal="left" indent="${o.indent}"/>` : o.right ? '<alignment horizontal="right"/>' : '';
    const x = `<xf numFmtId="${NUM_FMT[fmt]}" fontId="${o.font ?? 0}" fillId="0" borderId="${o.border ?? 0}" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1"${align ? ' applyAlignment="1"' : ''}>${align}</xf>`;
    const at = xfs.indexOf(x);
    return at >= 0 ? at : xfs.push(x) - 1;
  };
  style('text');

  const rows: string[] = [];
  const put = (cells: string[]) => rows.push(`<row r="${rows.length + 1}">${cells.join('')}</row>`);
  const str = (col: number, s: string, st: number) =>
    `<c r="${colName(col)}${rows.length + 1}" s="${st}" t="inlineStr"><is><t xml:space="preserve">${xml(s)}</t></is></c>`;
  const num = (col: number, v: string, st: number) => `<c r="${colName(col)}${rows.length + 1}" s="${st}"><v>${v}</v></c>`;

  sheet.heading.forEach((h, i) => put([str(0, h, style('text', { font: i === 0 ? 2 : i === 1 ? 1 : 0 }))]));
  if (sheet.heading.length) put([]);
  // A column of numbers has its title on the right, above them.
  const numeric = sheet.columns.map((_, i) => sheet.rows.some((r) => typeof r.cells[i] === 'object' && !('date' in (r.cells[i] as object))));
  put(sheet.columns.map((c, i) => str(i, c, style('text', { font: 1, border: 2, right: numeric[i] }))));
  const frozen = rows.length;

  const widths = sheet.columns.map((c) => width(c));
  for (const r of sheet.rows) {
    put(r.cells.map((c, i) => {
      const o = { font: r.bold ? 1 : 0, border: r.total ? 1 : 0 } as const;
      widths[i] = Math.max(widths[i] ?? 0, width(text(c)) + (i === 0 ? (r.indent ?? 0) * 2 : 0));
      if (typeof c === 'string') return str(i, c, style('text', { ...o, indent: i === 0 ? r.indent : 0 }));
      if ('money' in c) return num(i, plainUnits(c.money), style('money', o));
      if ('pct' in c) return num(i, (c.pct / 100).toFixed(4), style('pct', o));
      if ('int' in c) return num(i, String(c.int), style('text', o));
      return /^\d{4}-\d{2}-\d{2}$/.test(c.date) ? num(i, String(serial(c.date)), style('date', o)) : str(i, c.date, style('text', o));
    }));
  }

  const NS = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
  const REL = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
  const PKG = 'http://schemas.openxmlformats.org/package/2006';
  const head = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';
  // Sheet names: at most 31 characters, none of []:*?/\ and no outer quote.
  const tab = (sheet.heading[1] ?? 'Report').replace(/[[\]:*?/\\]/g, ' ').replace(/^'+|'+$/g, '').slice(0, 31).trim() || 'Report';
  const cols = widths.map((w, i) => `<col min="${i + 1}" max="${i + 1}" width="${Math.min(60, Math.max(12, w + 3))}" customWidth="1"/>`).join('');
  const line = (side: string, s: string) => (s ? `<${side} style="${s}"><color auto="1"/></${side}>` : `<${side}/>`);
  const border = (top: string, bottom: string) => `<border><left/><right/>${line('top', top)}${line('bottom', bottom)}<diagonal/></border>`;
  return zip([
    ['[Content_Types].xml', `${head}<Types xmlns="${PKG}/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`],
    ['_rels/.rels', `${head}<Relationships xmlns="${PKG}/relationships"><Relationship Id="rId1" Type="${REL}/officeDocument" Target="xl/workbook.xml"/></Relationships>`],
    ['xl/workbook.xml', `${head}<workbook xmlns="${NS}" xmlns:r="${REL}"><sheets><sheet name="${xml(tab)}" sheetId="1" r:id="rId1"/></sheets></workbook>`],
    ['xl/_rels/workbook.xml.rels', `${head}<Relationships xmlns="${PKG}/relationships"><Relationship Id="rId1" Type="${REL}/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="${REL}/styles" Target="styles.xml"/></Relationships>`],
    ['xl/worksheets/sheet1.xml', `${head}<worksheet xmlns="${NS}"><sheetPr><pageSetUpPr fitToPage="1"/></sheetPr><sheetViews><sheetView workbookViewId="0" showGridLines="0"><pane ySplit="${frozen}" topLeftCell="A${frozen + 1}" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>${cols}</cols><sheetData>${rows.join('')}</sheetData><pageSetup orientation="${sheet.columns.length > 6 ? 'landscape' : 'portrait'}" fitToWidth="1" fitToHeight="0"/></worksheet>`],
    ['xl/styles.xml', `${head}<styleSheet xmlns="${NS}"><numFmts count="3"><numFmt numFmtId="164" formatCode="#,##0.00;[Red]\\-#,##0.00"/><numFmt numFmtId="165" formatCode="0.0%"/><numFmt numFmtId="166" formatCode="yyyy\\-mm\\-dd"/></numFmts><fonts count="3"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="14"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="3">${border('', '')}${border('thin', '')}${border('', 'thin')}</borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="${xfs.length}">${xfs.join('')}</cellXfs></styleSheet>`],
  ]);
}

const CRC = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(b: Uint8Array): number {
  let c = 0xffffffff;
  for (const x of b) c = CRC[(c ^ x) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

/** An uncompressed ZIP archive of text files. */
function zip(files: [string, string][]): Uint8Array<ArrayBuffer> {
  const enc = new TextEncoder();
  const local: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let offset = 0;
  const le = (...v: [number, 2 | 4][]) => {
    const b = new Uint8Array(v.reduce((n, [, s]) => n + s, 0));
    const d = new DataView(b.buffer);
    let at = 0;
    for (const [x, s] of v) {
      if (s === 2) d.setUint16(at, x, true);
      else d.setUint32(at, x, true);
      at += s;
    }
    return b;
  };
  for (const [name, content] of files) {
    const n = enc.encode(name);
    const data = enc.encode(content);
    // Version 2.0, UTF-8 names, stored; dated 1980-01-01 (the format's zero).
    const meta: [number, 2 | 4][] = [[20, 2], [0x0800, 2], [0, 2], [0, 2], [0x21, 2], [crc32(data), 4], [data.length, 4], [data.length, 4], [n.length, 2], [0, 2]];
    local.push(le([0x04034b50, 4], ...meta), n, data);
    central.push(le([0x02014b50, 4], [20, 2], ...meta, [0, 2], [0, 2], [0, 2], [0, 4], [offset, 4]), n);
    offset += 30 + n.length + data.length;
  }
  const size = central.reduce((s, b) => s + b.length, 0);
  const parts = [...local, ...central, le([0x06054b50, 4], [0, 2], [0, 2], [files.length, 2], [files.length, 2], [size, 4], [offset, 4], [0, 2])];
  const out = new Uint8Array(parts.reduce((s, b) => s + b.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}
