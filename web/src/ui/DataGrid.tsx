import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { ChevronDown } from 'lucide-react';
import Highlight from '../components/Highlight';
import { useLang } from '../lib/i18n';
import { toUnits } from '../lib/money';
import { Checkbox } from './Checkbox';
import { EmptyState } from './EmptyState';
import { ErrorState } from './ErrorState';
import { Loading } from './Loading';
import { Panel } from './Panel';
import { Tooltip } from './Tooltip';
import { measureMoneyColumns, nodeText } from './grid/measure';

export type DataGridColumnType =
  | 'text'
  | 'code'
  | 'date'
  | 'money'
  | 'qty'
  | 'int'
  | 'badge'
  | 'link'
  | 'check'
  | 'actions'
  | 'custom';

export interface DataGridColumn<T> {
  id: string;
  header: string;
  headerTooltip?: string;
  type: DataGridColumnType;
  width: number;
  flex?: boolean;
  minWidth?: number;
  sortable?: boolean;
  sortValue?: (row: T) => string | bigint;
  render: (row: T) => ReactNode;
  negativeRed?: boolean;
}

export interface DataGridSelection {
  selectedKeys: Set<string>;
  onChange: (selectedKeys: Set<string>) => void;
  selectAll?: boolean;
}

export interface DataGridProps<T> {
  columns: DataGridColumn<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  loading?: boolean;
  reloading?: boolean;
  error?: string;
  onRetry?: () => void;
  empty: { title: string; description?: string; action?: { label: string; onClick: () => void } };
  filtered?: boolean;
  onClearFilter?: () => void;
  currentKey?: string;
  onRowSelect?: (row: T) => void;
  onRowActivate?: (row: T) => void;
  selection?: DataGridSelection;
  footer?: (column: DataGridColumn<T>) => ReactNode | null;
  rowMuted?: (row: T) => boolean;
  defaultSort?: { columnId: string; dir: 'asc' | 'desc' };
  highlight?: string;
  groupLevel?: (row: T) => 0 | 1 | 2;
  rowKind?: (row: T) => 'data' | 'subtotal' | 'total' | 'heading';
}

type SortState = { columnId: string; dir: 'asc' | 'desc' } | null;
type RowKind = 'data' | 'subtotal' | 'total' | 'heading';

const WINDOW_THRESHOLD = 200;
const WINDOW_OVERSCAN = 10;
const HORIZONTAL_KEY_STEP = 40;
const CHECK_COLUMN_ID = '__ui_grid_selection__';

const RIGHT_ALIGNED = new Set<DataGridColumnType>(['money', 'qty', 'int']);
const INTERACTIVE_SELECTOR =
  'a, button, input, select, textarea, [role="button"], [role="checkbox"]';

function isInteractive(target: EventTarget | null): boolean {
  return target instanceof Element && Boolean(target.closest(INTERACTIVE_SELECTOR));
}

function focusableIn(element: HTMLElement | null): HTMLElement[] {
  if (!element) return [];
  return Array.from(
    element.querySelectorAll<HTMLElement>(
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((node) => node.getClientRects().length > 0);
}

function TextCell({ text, query }: { text: string; query?: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [overflow, setOverflow] = useState(false);

  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    const update = () => setOverflow(element.scrollWidth > element.clientWidth);
    update();
    if (typeof ResizeObserver === 'undefined') return undefined;
    const observer = new ResizeObserver(update);
    observer.observe(element);
    return () => observer.disconnect();
  }, [text, query, overflow]);

  const content = query ? <Highlight text={text} query={query} /> : text;
  if (!overflow) return <span ref={ref} className="ui-datagrid-text">{content}</span>;
  return (
    <Tooltip content={text}>
      <span ref={ref} className="ui-datagrid-text">{content}</span>
    </Tooltip>
  );
}

function stateRow<T>(
  rowKey: (row: T) => string,
  selection: DataGridSelection,
  label: string,
): DataGridColumn<T> {
  return {
    id: CHECK_COLUMN_ID,
    header: '',
    type: 'check',
    width: 32,
    render: (row) => {
      const key = rowKey(row);
      return (
        <Checkbox
          checked={selection.selectedKeys.has(key)}
          ariaLabel={label}
          onChange={(checked) => {
            const next = new Set(selection.selectedKeys);
            if (checked) next.add(key);
            else next.delete(key);
            selection.onChange(next);
          }}
        />
      );
    },
  };
}

/** C-DATAGRID (05 §A). Read-only rows; cell controls are supplied by render. */
export function DataGrid<T>({
  columns,
  rows,
  rowKey,
  loading = false,
  reloading = false,
  error,
  onRetry,
  empty,
  filtered = false,
  onClearFilter,
  currentKey,
  onRowSelect,
  onRowActivate,
  selection,
  footer,
  rowMuted,
  defaultSort,
  highlight,
  groupLevel,
  rowKind,
}: DataGridProps<T>) {
  const { t } = useLang();
  const scrollRef = useRef<HTMLDivElement>(null);
  const rowRefs = useRef(new Map<number, HTMLTableRowElement>());
  const fallbackIndex = useRef(0);
  const [internalKey, setInternalKey] = useState<string | null>(null);
  const [sort, setSort] = useState<SortState>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [metrics, setMetrics] = useState({ rowHeight: 0, viewportHeight: 0 });

  const allColumns = useMemo(
    () => (selection ? [stateRow(rowKey, selection, t('ui.grid.selectRow')), ...columns] : columns),
    [columns, rowKey, selection, t],
  );

  const orderedRows = useMemo(() => {
    const active = sort ?? defaultSort ?? null;
    if (!active) return rows.map((row, index) => ({ row, index }));
    const column = columns.find((item) => item.id === active.columnId);
    if (!column) return rows.map((row, index) => ({ row, index }));
    const direction = active.dir === 'asc' ? 1 : -1;
    return rows
      .map((row, index) => ({ row, index }))
      .sort((a, b) => {
        const read = column.sortValue ?? ((row: T) => {
          if (column.type === 'money') return toUnits(nodeText(column.render(row)));
          return nodeText(column.render(row));
        });
        const av = read(a.row);
        const bv = read(b.row);
        const comparison = typeof av === 'bigint' && typeof bv === 'bigint'
          ? av < bv ? -1 : av > bv ? 1 : 0
          : String(av) < String(bv) ? -1 : String(av) > String(bv) ? 1 : 0;
        return comparison * direction || a.index - b.index;
      });
  }, [rows, columns, sort, defaultSort]);

  const resolvedIndex = Math.max(
    0,
    orderedRows.findIndex(({ row }) => rowKey(row) === (currentKey ?? internalKey)),
  );

  useEffect(() => {
    if (currentKey !== undefined || orderedRows.length === 0) return;
    setInternalKey((previous) => {
      if (previous && orderedRows.some(({ row }) => rowKey(row) === previous)) return previous;
      const index = Math.min(fallbackIndex.current, orderedRows.length - 1);
      return rowKey(orderedRows[index].row);
    });
  }, [orderedRows, currentKey, rowKey]);

  const moneyWidths = useMemo(() => {
    if (typeof document === 'undefined') return {};
    const style = getComputedStyle(document.documentElement);
    const context = document.createElement('canvas').getContext('2d');
    if (!context) return {};
    context.font = `${style.getPropertyValue('--text-base').trim()} ${style.getPropertyValue('--font-family').trim()}`;
    return measureMoneyColumns(columns, rows, {
      context,
      cellPadding: Number.parseFloat(style.getPropertyValue('--cell-px')) || 0,
    });
  }, [columns, rows, metrics.rowHeight]);

  useLayoutEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    const update = () => {
      const style = getComputedStyle(document.documentElement);
      setMetrics({
        rowHeight: Number.parseFloat(style.getPropertyValue('--row-h')) || 0,
        viewportHeight: scroller.clientHeight,
      });
    };
    update();
    if (typeof ResizeObserver === 'undefined') return undefined;
    const observer = new ResizeObserver(update);
    observer.observe(scroller);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    let frame = 0;
    const onScroll = () => {
      if (frame) return;
      frame = window.requestAnimationFrame(() => {
        frame = 0;
        setScrollTop(scroller.scrollTop);
      });
    };
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => {
      scroller.removeEventListener('scroll', onScroll);
      if (frame) window.cancelAnimationFrame(frame);
    };
  }, []);

  const focusRow = useCallback((index: number) => {
    const scroller = scrollRef.current;
    const rowHeight = metrics.rowHeight;
    if (!scroller || !rowHeight) return;
    const header = scroller.querySelector<HTMLElement>('thead')?.offsetHeight ?? 0;
    const footerHeight = scroller.querySelector<HTMLElement>('tfoot')?.offsetHeight ?? 0;
    const top = index * rowHeight;
    const bottom = top + rowHeight;
    if (top < scroller.scrollTop + header) scroller.scrollTop = Math.max(0, top - header);
    else if (bottom > scroller.scrollTop + scroller.clientHeight - footerHeight) {
      scroller.scrollTop = bottom - scroller.clientHeight + footerHeight;
    }
    window.requestAnimationFrame(() => rowRefs.current.get(index)?.focus());
  }, [metrics.rowHeight]);

  const setCurrent = useCallback((index: number, focus = true) => {
    const entry = orderedRows[index];
    if (!entry) return;
    fallbackIndex.current = index;
    if (currentKey === undefined) setInternalKey(rowKey(entry.row));
    onRowSelect?.(entry.row);
    if (focus) focusRow(index);
  }, [orderedRows, currentKey, rowKey, onRowSelect, focusRow]);

  const moveCurrent = useCallback((index: number) => {
    const next = Math.max(0, Math.min(orderedRows.length - 1, index));
    if (next !== resolvedIndex) setCurrent(next);
    else focusRow(next);
  }, [orderedRows.length, resolvedIndex, setCurrent, focusRow]);

  const toggleRow = useCallback((key: string) => {
    if (!selection) return;
    const next = new Set(selection.selectedKeys);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    selection.onChange(next);
  }, [selection]);

  function handleRowClick(event: MouseEvent<HTMLTableRowElement>, index: number) {
    if (isInteractive(event.target)) return;
    setCurrent(index);
  }

  function handleKeyDown(event: KeyboardEvent<HTMLTableRowElement>, index: number) {
    if (event.nativeEvent.isComposing) return;
    const row = rowRefs.current.get(index);
    if (!row) return;
    const active = document.activeElement;
    const insideControl = row?.contains(active) && active !== row;

    if (event.key === 'Escape' && insideControl) {
      event.preventDefault();
      row?.focus();
      return;
    }
    if (event.key === 'Tab') {
      const controls = focusableIn(row);
      const position = active instanceof HTMLElement ? controls.indexOf(active) : -1;
      if (insideControl && position >= 0) {
        if (!event.shiftKey && position < controls.length - 1) return;
        if (event.shiftKey && position > 0) return;
      } else if (!event.shiftKey && controls.length > 0) {
        event.preventDefault();
        controls[0].focus();
        return;
      }
      if (insideControl || !event.shiftKey || position !== 0) {
        event.preventDefault();
        const candidates = Array.from(document.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        )).filter((node) => node.getClientRects().length > 0 && !scrollRef.current?.contains(node));
        const target = event.shiftKey
          ? candidates.reverse().find((node) => Boolean(row?.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_PRECEDING))
          : candidates.find((node) => Boolean(row?.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING));
        target?.focus();
      }
      return;
    }
    if (insideControl) return;

    const headerHeight = scrollRef.current?.querySelector<HTMLElement>('thead')?.offsetHeight ?? 0;
    const footerHeight = scrollRef.current?.querySelector<HTMLElement>('tfoot')?.offsetHeight ?? 0;
    const page = Math.max(1, Math.floor((metrics.viewportHeight - headerHeight - footerHeight) / Math.max(metrics.rowHeight, 1)));
    switch (event.key) {
      case 'ArrowUp':
        event.preventDefault();
        moveCurrent(index - 1);
        break;
      case 'ArrowDown':
        event.preventDefault();
        moveCurrent(index + 1);
        break;
      case 'PageUp':
        event.preventDefault();
        moveCurrent(index - page);
        break;
      case 'PageDown':
        event.preventDefault();
        moveCurrent(index + page);
        break;
      case 'Home':
        event.preventDefault();
        moveCurrent(0);
        break;
      case 'End':
        event.preventDefault();
        moveCurrent(orderedRows.length - 1);
        break;
      case 'Enter':
        if (onRowActivate) {
          event.preventDefault();
          onRowActivate(orderedRows[index].row);
        }
        break;
      case ' ':
        if (selection) {
          event.preventDefault();
          toggleRow(rowKey(orderedRows[index].row));
        }
        break;
      case 'a':
        if ((event.ctrlKey || event.metaKey) && selection?.selectAll) {
          event.preventDefault();
          selection.onChange(new Set(orderedRows.map(({ row }) => rowKey(row))));
        }
        break;
      case 'ArrowLeft':
        event.preventDefault();
        if (scrollRef.current) scrollRef.current.scrollLeft -= HORIZONTAL_KEY_STEP;
        break;
      case 'ArrowRight':
        event.preventDefault();
        if (scrollRef.current) scrollRef.current.scrollLeft += HORIZONTAL_KEY_STEP;
        break;
      default:
        break;
    }
  }

  function cycleSort(column: DataGridColumn<T>) {
    const active = sort ?? defaultSort ?? null;
    if (!active || active.columnId !== column.id) setSort({ columnId: column.id, dir: 'asc' });
    else if (active.dir === 'asc') setSort({ columnId: column.id, dir: 'desc' });
    else setSort(null);
  }

  const virtual = orderedRows.length > WINDOW_THRESHOLD && metrics.rowHeight > 0;
  const start = virtual
    ? Math.max(0, Math.floor(scrollTop / metrics.rowHeight) - WINDOW_OVERSCAN)
    : 0;
  const end = virtual
    ? Math.min(orderedRows.length, Math.ceil((scrollTop + metrics.viewportHeight) / metrics.rowHeight) + WINDOW_OVERSCAN)
    : orderedRows.length;
  const visible = orderedRows.slice(start, end);
  const activeSort = sort ?? defaultSort ?? null;
  const minWidth = allColumns.reduce((sum, column) => sum + (moneyWidths[column.id] ?? column.minWidth ?? column.width), 0);
  const hasState = loading || Boolean(error) || orderedRows.length === 0;
  const emptyAction = filtered && onClearFilter
    ? { label: t('search.clear'), onClick: onClearFilter }
    : empty.action;

  return (
    <Panel padding="none" fill>
      <div className="ui-datagrid-panel">
        {reloading && !loading && <Loading variant="bar" />}
        <div className="grid-scroll ui-datagrid-scroll" ref={scrollRef}>
          <table
            className="ui-datagrid"
            role="grid"
            aria-rowcount={orderedRows.length + 1 + (footer ? 1 : 0)}
            aria-colcount={allColumns.length}
            aria-busy={loading || reloading || undefined}
            style={{ width: `max(100%, ${minWidth}px)` }}
          >
            <colgroup>
              {allColumns.map((column) => (
                <col
                  key={column.id}
                  className={[
                    column.flex ? 'is-flex' : '',
                    selection && column.id === CHECK_COLUMN_ID ? 'is-check' : '',
                    column.id === columns[0]?.id ? 'is-first-data' : '',
                    column.type === 'actions' ? 'is-actions' : '',
                  ].filter(Boolean).join(' ')}
                  style={column.flex
                    ? { width: 'auto', minWidth: moneyWidths[column.id] ?? column.minWidth ?? column.width }
                    : { width: moneyWidths[column.id] ?? column.width }}
                />
              ))}
            </colgroup>
            <thead>
              <tr>
                {allColumns.map((column) => {
                  const sortable = column.sortable && !hasState;
                  const direction = activeSort?.columnId === column.id ? activeSort.dir : undefined;
                  const label = column.headerTooltip
                    ? <Tooltip content={column.headerTooltip}><span>{column.header}</span></Tooltip>
                    : column.header;
                  return (
                    <th
                      key={column.id}
                      scope="col"
                      className={[
                        RIGHT_ALIGNED.has(column.type) ? 'is-numeric' : '',
                        column.type === 'check' ? 'is-center' : '',
                        selection && column.id === CHECK_COLUMN_ID ? 'is-check' : '',
                        column.id === columns[0]?.id ? 'is-first-data' : '',
                        column.type === 'actions' ? 'is-actions' : '',
                      ].filter(Boolean).join(' ')}
                      aria-sort={sortable ? direction === 'asc' ? 'ascending' : direction === 'desc' ? 'descending' : 'none' : undefined}
                    >
                      {sortable ? (
                        <button type="button" className="ui-datagrid-sort" onClick={() => cycleSort(column)}>
                          <span>{label}</span>
                          {direction && <ChevronDown aria-hidden="true" className={direction === 'asc' ? 'is-ascending' : ''} />}
                        </button>
                      ) : label}
                    </th>
                  );
                })}
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr className="ui-datagrid-state-row">
                  <td colSpan={allColumns.length}>
                    <Loading variant="skeleton-table" columns={columns.map((column) => ({ key: column.id, label: '', width: column.width }))} />
                  </td>
                </tr>
              ) : error ? (
                <tr className="ui-datagrid-state-row">
                  <td colSpan={allColumns.length}>
                    <ErrorState message={error} onRetry={onRetry ?? (() => undefined)} />
                  </td>
                </tr>
              ) : orderedRows.length === 0 ? (
                <tr className="ui-datagrid-state-row">
                  <td colSpan={allColumns.length}>
                    <EmptyState kind={filtered ? 'filtered' : 'none'} title={empty.title} description={empty.description} action={emptyAction} />
                  </td>
                </tr>
              ) : (
                <>
                  {virtual && start > 0 && <tr aria-hidden="true" className="ui-datagrid-spacer"><td colSpan={allColumns.length} style={{ height: start * metrics.rowHeight }} /></tr>}
                  {visible.map(({ row }, offset) => {
                    const index = start + offset;
                    const key = rowKey(row);
                    const kind: RowKind = rowKind?.(row) ?? 'data';
                    const selected = selection?.selectedKeys.has(key) ?? false;
                    const muted = rowMuted?.(row) ?? false;
                    const group = groupLevel?.(row) ?? 0;
                    return (
                      <tr
                        key={key}
                        ref={(node) => {
                          if (node) rowRefs.current.set(index, node);
                          else rowRefs.current.delete(index);
                        }}
                        data-row-index={index}
                        className={[
                          'ui-datagrid-row',
                          `is-${kind}`,
                          index === resolvedIndex ? 'is-current' : '',
                          selected ? 'is-selected' : '',
                          muted ? 'is-muted' : '',
                        ].filter(Boolean).join(' ')}
                        tabIndex={index === resolvedIndex ? 0 : -1}
                        aria-rowindex={index + 2}
                        aria-selected={selection ? selected : undefined}
                        onClick={(event) => handleRowClick(event, index)}
                        onDoubleClick={(event) => {
                          if (!isInteractive(event.target)) onRowActivate?.(row);
                        }}
                        onKeyDown={(event) => handleKeyDown(event, index)}
                      >
                        {allColumns.map((column) => {
                          const headingAmount = kind === 'heading' && (column.type === 'money' || column.type === 'qty');
                          const content = headingAmount ? null : column.render(row);
                          const text = nodeText(content);
                          const displayContent = text && (column.type === 'text' || column.type === 'code' || column.type === 'date')
                            ? <TextCell text={text} query={highlight} />
                            : content;
                          const numeric = RIGHT_ALIGNED.has(column.type);
                          const negative = column.negativeRed && numeric && toUnits(text) < 0n;
                          return (
                            <td
                              key={column.id}
                              className={[
                                numeric ? 'is-numeric' : '',
                                column.type === 'check' ? 'is-center is-check-cell' : '',
                                selection && column.id === CHECK_COLUMN_ID ? 'is-check' : '',
                                column.id === columns[0]?.id ? 'is-first-data' : '',
                                group && column.id === (selection ? columns[0]?.id : allColumns[0]?.id) ? 'is-grouped' : '',
                                column.type === 'actions' ? 'is-actions' : '',
                                negative ? 'is-negative' : '',
                              ].filter(Boolean).join(' ')}
                              style={group && column.id === (selection ? columns[0]?.id : allColumns[0]?.id)
                                ? { paddingLeft: group === 1
                                  ? 'calc(var(--cell-px) + var(--space-4))'
                                  : 'calc(var(--cell-px) + var(--space-4) + var(--space-4))' }
                                : undefined}
                              onClick={(event) => selection && column.id === CHECK_COLUMN_ID && !isInteractive(event.target) ? toggleRow(key) : undefined}
                            >
                              {displayContent}
                            </td>
                          );
                        })}
                      </tr>
                    );
                  })}
                  {virtual && end < orderedRows.length && <tr aria-hidden="true" className="ui-datagrid-spacer"><td colSpan={allColumns.length} style={{ height: (orderedRows.length - end) * metrics.rowHeight }} /></tr>}
                </>
              )}
            </tbody>
            {footer && !loading && !error && orderedRows.length > 0 && (
              <tfoot>
                <tr>
                  {allColumns.map((column) => (
                    <td
                      key={column.id}
                      className={[
                        RIGHT_ALIGNED.has(column.type) ? 'is-numeric' : '',
                        selection && column.id === CHECK_COLUMN_ID ? 'is-check' : '',
                        column.id === columns[0]?.id ? 'is-first-data' : '',
                        column.type === 'actions' ? 'is-actions' : '',
                      ].filter(Boolean).join(' ')}
                    >
                      {footer(column)}
                    </td>
                  ))}
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      </div>
    </Panel>
  );
}

