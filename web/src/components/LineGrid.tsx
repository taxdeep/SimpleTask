import { KeyboardEvent, ReactNode, useEffect, useRef, useState, useMemo } from 'react';
import { useLang } from '../lib/i18n';

/**
 * LineGrid — an Excel-style editable detail grid, the workhorse of the AP/AR/GL
 * entry screens.
 *
 * Why this exists: the old entry screens used a plain <table> with a <label>
 * above every field, which is both wide and shallow — one line occupied the
 * height of a label plus an input, and a 20-line invoice scrolled far. Real
 * accounting software (QuickBooks, Sage) presents the detail as a dense grid:
 * a line-number gutter, a fixed header row, and cells you type into directly.
 * That is what this component is.
 *
 * Cells are defined by `cols`, ordered left to right. Each column is either
 * a free cell (rendered as `type: 'text' | 'amount' | 'select'`) or a custom
 * one via `render`. Keyboard:
 *   Enter  → commit, then move to the first editable cell of the next line
 *   Tab    → next editable cell (row-major); Shift+Tab reverses
 *   ArrowDown/Up → the same cell one line over
 *   Backspace on an empty cell → delete the line (when onRemoval is set)
 */
export type CellKind = 'text' | 'amount' | 'select' | 'date' | 'int';

export interface GridColumn<T> {
  /** Column header label. */
  title: ReactNode;
  /** CSS class for the header cell. */
  className?: string;
  /** How to read the value from a row. Defaults to `row[title]`. */
  get?: (row: T) => string;
  /**
   * How to write the value back. Omit for a read-only column.
   */
  set?: (row: T, value: string) => void;
  /** Called when an input cell loses focus (e.g. to tidy what was typed). */
  commit?: (row: T) => void;
  /** Cell kind; drives inputMode / number formatting. Default 'text'. */
  kind?: CellKind;
  /** Fixed pixel width for the column (Excel-like column widths). */
  width?: number;
  /** Placeholder for empty cells. */
  placeholder?: string;
  /** Options for kind === 'select'. */
  options?: { value: string; label: string }[];
  /** Render a custom cell instead of an input. Takes priority over kind. */
  render?: (row: T, idx: number) => ReactNode;
  /** Whether the cell participates in keyboard navigation. */
  editable?: boolean;
}

export interface LineGridProps<T> {
  rows: T[];
  cols: GridColumn<T>[];
  /** Row key accessor. Defaults to index. */
  keyOf?: (row: T, idx: number) => string;
  /** Delete the line at idx. When absent, deletion is disabled. */
  onRemove?: (idx: number) => void;
  /**
   * When set, pressing Enter on the last line's last cell calls this (the
   * parent appends a new line) instead of advancing into nowhere.
   */
  onEnterNewLine?: () => void;
  /**
   * Bulk paste hook. The parent receives a 2D array of pasted text (from an
   * Excel/TSV clipboard) and the row index where the paste started. The parent
   * is responsible for appending rows as needed and writing the values through
   * the column `set` callbacks. LineGrid only parses and locates the anchor.
   */
  onPasteGrid?: (startRow: number, data: string[][]) => void;
  /**
   * Drag-fill hook (Excel-style fill handle): the user dragged the fill handle
   * of the cell at `col` from `startRow` down to `endRow`. The parent writes
   * the cell's value into rows startRow+1..endRow of the same column.
   */
  onFillDown?: (startRow: number, col: number, value: string, endRow: number) => void;
  /** Also take a multi-cell paste into picker (render) cells. */
  pasteInPickers?: boolean;
  /** First look at a key in a cell; return true when it was handled. */
  onCellKey?: (e: KeyboardEvent, row: number, col: number) => boolean;
  /** Extra controls at the end of each line, before the delete button. */
  rowActions?: (idx: number) => ReactNode;
  /** Placeholder shown when rows is empty. */
  empty?: ReactNode;
  /**
   * A sticky footer row rendered beneath the grid (totals / balance). Rendered
   * inside the table so its columns align with the header.
   */
  footer?: (col: GridColumn<T>, idx: number) => ReactNode;
  className?: string;
}

/** Format a float as a right-aligned money string with two decimals. */
export function fmtAmount(n: number, digits = 2): string {
  return n.toLocaleString('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

/**
 * LineGrid renders the dense, Excel-like detail grid shared by the AP bill,
 * AR invoice and GL journal entry screens.
 *
 * It owns cell focus and keyboard flow, but not the data: the parent still
 * owns `rows` and mutates them through `cols[i].set`.
 */
export default function LineGrid<T>({
  rows,
  cols,
  keyOf,
  onRemove,
  onEnterNewLine,
  onPasteGrid,
  onFillDown,
  pasteInPickers,
  onCellKey,
  rowActions,
  empty,
  footer,
  className,
}: LineGridProps<T>) {
  const { t } = useLang();
  // Drag-fill state: which cell's fill handle is being dragged, the value to
  // copy, and how far down the drag currently reaches.
  const [fill, setFill] = useState<{ row: number; col: number; value: string; endRow: number } | null>(null);
  const gridRef = useRef<HTMLTableElement | null>(null);

  function startFill(r: number, c: number, value: string, e: React.MouseEvent) {
    e.preventDefault();
    setFill({ row: r, col: c, value, endRow: r });
  }

  // While dragging, track the row under the pointer to extend the fill range.
  // Dragging past the last line estimates how many extra lines to add (by row
  // height), so the user can pull the handle down to append many lines.
  useEffect(() => {
    if (!fill) return;
    const anchor = fill;
    function onMove(ev: MouseEvent) {
      const grid = gridRef.current;
      if (!grid) return;
      const bodyRows = grid.querySelectorAll('tbody tr');
      if (bodyRows.length === 0) return;
      let endRow = anchor.row;
      let rowH = 30;
      for (let i = 0; i < bodyRows.length; i++) {
        const rect = bodyRows[i].getBoundingClientRect();
        rowH = rect.height || rowH;
        if (ev.clientY >= rect.top && ev.clientY <= rect.bottom) endRow = i;
      }
      // Past the last existing line: estimate extra lines by row height.
      const lastRect = bodyRows[bodyRows.length - 1].getBoundingClientRect();
      if (ev.clientY > lastRect.bottom) {
        const extra = Math.floor((ev.clientY - lastRect.bottom) / rowH) + 1;
        endRow = bodyRows.length - 1 + extra;
      }
      setFill((f) => (f && f.endRow !== endRow ? { ...f, endRow } : f));
    }
    function onUp() {
      setFill((f) => {
        if (f && f.endRow > f.row && onFillDown) {
          onFillDown(f.row, f.col, f.value, f.endRow);
        }
        return null;
      });
    }
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, [fill, onFillDown]);

  // The columns that accept keyboard input, in visual order.
  const navCols = useMemo(
    () => cols.map((c, i) => ({ col: c, idx: i })).filter(({ col }) => col.set || col.render),
    [cols],
  );

  /** All editable cell coordinates in row-major order, as "rIdx,cIdx". */
  const cells = useMemo(() => {
    const out: { r: number; c: number }[] = [];
    for (let r = 0; r < rows.length; r++) {
      for (const { idx: c } of navCols) out.push({ r, c });
    }
    return out;
  }, [rows, navCols]);

  /**
   * Move focus between cells. Direction is +1 (Enter/ArrowDown → next line's
   * same column; Tab → next cell), -1 (Shift+Tab), or 'down'/'up' (same cell,
   * one row over).
   */
  function move(from: { r: number; c: number }, dir: number | 'down' | 'up') {
    const pos = cells.findIndex((x) => x.r === from.r && x.c === from.c);
    let target: number;
    if (dir === 'down') target = cells.findIndex((x) => x.r === from.r + 1 && x.c === from.c);
    else if (dir === 'up') target = cells.findIndex((x) => x.r === from.r - 1 && x.c === from.c);
    else target = pos + dir;
    if (target < 0 || target >= cells.length) return;
    const cell = cells[target];
    // The data attributes sit on the <td>, which isn't focusable: focus the
    // input / picker inside it. Scoped to this grid so two grids on one page
    // don't steal each other's focus.
    const td = gridRef.current?.querySelector<HTMLElement>(
      `[data-grid-r="${cell.r}"][data-grid-c="${cell.c}"]`,
    );
    td?.querySelector<HTMLElement>('input, select, textarea, button')?.focus();
  }

  /**
   * Paste from a clipboard grid (Excel / TSV). If the parent supplied an
   * onPasteGrid hook, hand it the parsed 2D array anchored at the focused row
   * so it can append rows and fill the columns. Otherwise fall back to filling
   * only the current cell with the first value.
   */
  function handlePaste(e: React.ClipboardEvent, r: number, c: number) {
    const text = e.clipboardData?.getData('text/plain') ?? '';
    if (!text) return;
    const rows2d = text
      .replace(/\r\n/g, '\n')
      .replace(/\r/g, '\n')
      .split('\n')
      .filter((line, i, arr) => line !== '' || i < arr.length - 1)
      .map((line) => line.split('\t'));
    if (rows2d.length === 0) return;
    const multi = rows2d.length > 1 || rows2d[0].length > 1;
    if (!multi) return; // single value: let the input handle it natively
    e.preventDefault();
    // Anchor at the focused column: pad leading empty columns so the pasted
    // values land in the visual column the user pasted into. Padded cells are
    // undefined (not ""), which tells the parent "this column wasn't pasted".
    const padded = rows2d.map((rowVals) => {
      const lead = new Array(c).fill(undefined) as string[];
      return [...lead, ...rowVals];
    });
    if (onPasteGrid) onPasteGrid(r, padded);
  }

  function handleKey(e: KeyboardEvent, r: number, c: number) {
    // Enter and the arrows belong to the input method while it is composing.
    if (e.nativeEvent.isComposing) return;
    if (onCellKey?.(e, r, c)) {
      e.preventDefault();
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      const isLast = r === rows.length - 1;
      // Enter commits and either advances to the next line or appends one.
      const next = cells.findIndex((x) => x.r === r + 1);
      // move() steps relative to the current cell: jump to the next line's
      // first editable cell.
      const here = cells.findIndex((x) => x.r === r && x.c === c);
      if (next >= 0) move({ r, c }, next - here);
      else if (isLast && onEnterNewLine) {
        onEnterNewLine();
        // Go to the line just added, once it is there.
        setTimeout(() => gridRef.current
          ?.querySelector<HTMLElement>(`[data-grid-r="${r + 1}"] input, [data-grid-r="${r + 1}"] select`)?.focus(), 0);
      }
      return;
    }
    if (e.key === 'Tab') {
      e.preventDefault();
      move({ r, c }, e.shiftKey ? -1 : 1);
      return;
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      move({ r, c }, 'down');
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      move({ r, c }, 'up');
    }
  }

  if (rows.length === 0 && empty) return <div className={`grid-empty ${className ?? ''}`}>{empty}</div>;

  return (
    <table className={`lines grid ${className ?? ''}`} ref={gridRef}>
      <thead>
        <tr>
          <th className="grid-num" aria-hidden />
          {cols.map((c, i) => (
            <th key={i} className={c.className} style={c.width ? { width: c.width } : undefined}>
              {c.title}
            </th>
          ))}
          {rowActions && <th className="grid-actions" aria-hidden />}
          {onRemove && <th className="grid-del" aria-hidden />}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, r) => (
          <tr key={keyOf ? keyOf(row, r) : r} className="grid-row">
            <td className="grid-num">{r + 1}</td>
            {cols.map((col, c) => {
              const val = col.get ? col.get(row) : '';
              const inFillRange = fill && fill.col === c && r > fill.row && r <= fill.endRow;
              return (
                <td key={c} className={`${col.className ?? ''} ${inFillRange ? 'cell-filled' : ''}`} data-grid-r={r} data-grid-c={c}>
                  {col.render ? (
                    // Custom cells (e.g. a Combobox picker) join the grid's
                    // keyboard flow. A cell that handled the key itself (an
                    // open picker menu) calls preventDefault, and native
                    // <select>s keep their own arrow keys.
                    <div
                      className="cell-wrap"
                      onPaste={pasteInPickers ? (e) => handlePaste(e, r, c) : undefined}
                      onKeyDown={(e) => {
                        if (e.defaultPrevented) return;
                        if ((e.target as HTMLElement).tagName === 'SELECT' && e.key.startsWith('Arrow')) return;
                        handleKey(e, r, c);
                      }}
                    >
                      {col.render(row, r)}
                    </div>
                  ) : !col.set ? (
                    val
                  ) : (
                    <div className="cell-wrap">
                      <input
                        className={`cell cell-${col.kind ?? 'text'}`}
                        type={col.kind === 'date' ? 'date' : 'text'}
                        aria-label={typeof col.title === 'string' ? col.title : undefined}
                        inputMode={col.kind === 'amount' || col.kind === 'int' ? 'decimal' : undefined}
                        value={val}
                        placeholder={col.placeholder}
                        onKeyDown={(e) => handleKey(e, r, c)}
                        onPaste={(e) => handlePaste(e, r, c)}
                        onChange={(e) => col.set!(row, e.target.value)}
                        onBlur={col.commit ? () => col.commit!(row) : undefined}
                      />
                      {onFillDown && (
                        <span
                          className="fill-handle"
                          title={t('grid.fillDown')}
                          onMouseDown={(e) => startFill(r, c, val, e)}
                        />
                      )}
                    </div>
                  )}
                </td>
              );
            })}
            {rowActions && <td className="grid-actions">{rowActions(r)}</td>}
            {onRemove && (
              <td className="grid-del">
                <button type="button" className="ghost danger grid-del-btn" onClick={() => onRemove(r)} title={t('grid.removeRow')}>
                  ✕
                </button>
              </td>
            )}
          </tr>
        ))}
        {footer && (
          <tr className="grid-footer">
            <td className="grid-num" />
            {cols.map((col, i) => (
              <td key={i} className={col.className}>
                {footer(col, i)}
              </td>
            ))}
            {rowActions && <td className="grid-actions" />}
            {onRemove && <td className="grid-del" />}
          </tr>
        )}
      </tbody>
    </table>
  );
}
