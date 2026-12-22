import { Fragment, type ReactNode } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { fmtUnits, toUnits } from '../lib/money';
import type { Cell, SheetRow } from '../lib/exportSheet';
import { useLang, type TKey } from '../lib/i18n';
import type { StatementNode } from '../lib/types';

/**
 * A displayed column of a statement: one of the statement's own amount
 * columns, or the change / % change between two of them (comparison).
 */
export type ColSpec =
  | { kind: 'value'; index: number; label: string; title?: string; drill?: boolean }
  /** An amount as a percentage: of the same line in another column, or of a line's amount in its own column (denom, filled in by withShares). */
  | { kind: 'share'; index: number; of: 'pct_col' | 'pct_expense' | 'pct_income'; denom?: bigint; label: string; title?: string }
  | { kind: 'share'; index: number; of: 'pct_row'; rowTotal: number; label: string; title?: string }
  | { kind: 'change'; cur: number; prev: number; label: string }
  | { kind: 'pct'; cur: number; prev: number; label: string };

/** A node's stable id: its path of keys / codes. */
const nodeId = (parent: string, n: StatementNode) => `${parent}/${n.kind}:${n.key ?? n.code ?? ''}`;

/** Every collapsible node id of a statement (sections and parent accounts). */
export function collapsibleIds(rows: StatementNode[], parent = ''): string[] {
  const out: string[] = [];
  for (const n of rows) {
    if (n.children?.length) {
      const id = nodeId(parent, n);
      out.push(id, ...collapsibleIds(n.children, id));
    }
  }
  return out;
}

function cell(values: string[] | undefined, c: ColSpec): { units?: bigint; pct?: number; text: string } {
  if (!values) return { text: '' };
  if (c.kind === 'value') {
    const u = toUnits(values[c.index]);
    return { units: u, text: fmtUnits(u) };
  }
  if (c.kind === 'share') {
    const base = c.of === 'pct_row' ? toUnits(values[c.rowTotal]) : c.denom ?? 0n;
    if (base === 0n) return { text: '' };
    // Of the base's size: a net loss does not turn every sign around.
    const pct = (Number(toUnits(values[c.index])) / Math.abs(Number(base))) * 100;
    return { pct, text: `${pct.toFixed(1)}%` };
  }
  const cur = toUnits(values[c.cur]);
  const prev = toUnits(values[c.prev]);
  const change = cur - prev;
  if (c.kind === 'change') return { units: change, text: fmtUnits(change) };
  if (prev === 0n) return { text: '' };
  const pct = (Number(change) / Math.abs(Number(prev))) * 100;
  return { pct, text: `${pct.toFixed(1)}%` };
}

/**
 * Fill in what the percentage columns are of: total income, total expenses, or
 * the statement's own total (net income; total assets on a balance sheet).
 */
export function withShares(columns: ColSpec[], rows: StatementNode[]): ColSpec[] {
  const amounts = (key: string) => {
    const n = rows.find((r) => r.key === key);
    return n?.kind === 'section' ? n.total : n?.amounts;
  };
  const base = {
    pct_income: amounts('income'),
    pct_expense: amounts('expense'),
    pct_col: amounts('assets') ?? amounts('net_income'),
  };
  return columns.map((c) => (c.kind === 'share' && c.of !== 'pct_row' ? { ...c, denom: toUnits(base[c.of]?.[c.index]) } : c));
}

/** The label of a statement line. */
export function useNodeLabel() {
  const { t } = useLang();
  const label = (n: StatementNode): string => {
    switch (n.kind) {
      case 'section':
        return t(`report.sec.${n.key}` as TKey);
      case 'summary':
        return t(`report.sum.${n.key}` as TKey);
      case 'computed':
        return t(`report.comp.${n.key}` as TKey);
      default:
        return `${n.code} ${n.name}`;
    }
  };
  const totalLabel = (n: StatementNode): string =>
    n.kind === 'section'
      ? t('report.totalOf').replace('{x}', label(n))
      : t('report.totalFor').replace('{x}', label(n));
  return { label, totalLabel };
}

interface Props {
  rows: StatementNode[];
  columns: ColSpec[];
  collapsed: Set<string>;
  onToggle: (id: string) => void;
  /** Open an account's transactions for a column. */
  onDrill?: (code: string, index: number) => void;
}

/**
 * StatementTable renders a statement tree QuickBooks-style: section
 * headings, accounts with their sub-accounts, "Total …" lines and result
 * lines. A collapsed section or parent shows its total on its own line.
 */
export default function StatementTable({ rows, columns, collapsed, onToggle, onDrill }: Props) {
  const { t } = useLang();
  const { label, totalLabel } = useNodeLabel();

  // blankZero: a parent account's own line with nothing posted to it.
  const amountCells = (values: string[] | undefined, code?: string, blankZero = false) =>
    columns.map((c, i) => {
      const v = cell(values, c);
      if (blankZero && v.units === 0n) return <td key={i} className="num" />;
      const neg = v.units !== undefined && v.units < 0n;
      const drill = code && onDrill && c.kind === 'value' && c.drill !== false && v.units !== undefined;
      return (
        <td key={i} className={`num${neg ? ' neg' : ''}`}>
          {drill ? (
            <button className="link stmt-drill" onClick={() => onDrill!(code!, c.index)} title={t('report.drillHint')}>
              {v.text}
            </button>
          ) : (
            v.text
          )}
        </td>
      );
    });

  const caret = (id: string) => {
    const Icon = collapsed.has(id) ? ChevronRight : ChevronDown;
    return (
      <button className="stmt-caret" onClick={() => onToggle(id)} aria-expanded={!collapsed.has(id)}>
        <Icon size={14} />
      </button>
    );
  };

  const render = (nodes: StatementNode[], depth: number, parent: string): ReactNode =>
    nodes.map((n) => {
      const id = nodeId(parent, n);
      const pad = { paddingLeft: `${8 + depth * 16}px` };
      const hasKids = !!n.children?.length;
      const shut = hasKids && collapsed.has(id);
      if (n.kind === 'section') {
        return (
          <Fragment key={id}>
            <tr className={`stmt-section depth-${depth}`}>
              <td style={pad}>{hasKids && caret(id)}{label(n)}</td>
              {shut ? amountCells(n.total) : columns.map((_, i) => <td key={i} />)}
            </tr>
            {!shut && render(n.children ?? [], depth + 1, id)}
            {!shut && (
              <tr className={`stmt-total depth-${depth}`}>
                <td style={pad}>{totalLabel(n)}</td>
                {amountCells(n.total)}
              </tr>
            )}
          </Fragment>
        );
      }
      if (n.kind === 'account') {
        return (
          <Fragment key={id}>
            <tr className={`stmt-account${n.inactive ? ' muted' : ''}`}>
              <td style={pad}>
                {hasKids ? caret(id) : <span className="stmt-caret-space" />}
                {label(n)}
              </td>
              {amountCells(shut ? n.total : n.amounts, n.code, hasKids && !shut)}
            </tr>
            {hasKids && !shut && render(n.children ?? [], depth + 1, id)}
            {hasKids && !shut && (
              <tr className="stmt-subtotal">
                <td style={pad}><span className="stmt-caret-space" />{totalLabel(n)}</td>
                {amountCells(n.total)}
              </tr>
            )}
          </Fragment>
        );
      }
      const hint = n.kind === 'computed' ? t(`report.comp.${n.key}Hint` as TKey) : undefined;
      return (
        <tr key={id} className={n.kind === 'computed' ? 'stmt-computed' : `stmt-summary depth-${depth}`}>
          <td style={pad} title={hint}>
            {n.kind === 'computed' && <span className="stmt-caret-space" />}
            {label(n)}
          </td>
          {amountCells(n.amounts)}
        </tr>
      );
    });

  return <tbody>{render(rows, 0, '')}</tbody>;
}

/** The statement as export rows. A collapsed node is one line with its total. */
export function statementRows(
  rows: StatementNode[],
  columns: ColSpec[],
  label: (n: StatementNode) => string,
  totalLabel: (n: StatementNode) => string,
  collapsed: Set<string> = new Set(),
): SheetRow[] {
  const out: SheetRow[] = [];
  const amount = (values: string[] | undefined, c: ColSpec): Cell => {
    const v = cell(values, c);
    return v.units !== undefined ? { money: v.units } : v.pct !== undefined ? { pct: v.pct } : '';
  };
  const line = (name: string, indent: number, values?: string[], look: Partial<SheetRow> = {}) =>
    out.push({ cells: [name, ...columns.map((c) => amount(values, c))], indent, ...look });
  const walk = (nodes: StatementNode[], depth: number, parent: string) => {
    for (const n of nodes) {
      const id = nodeId(parent, n);
      if (n.children?.length && collapsed.has(id)) {
        line(label(n), depth, n.total, n.kind === 'section' ? { bold: true, shade: true } : {});
      } else if (n.kind === 'section') {
        line(label(n), depth, undefined, { bold: true, shade: true });
        walk(n.children ?? [], depth + 1, id);
        line(totalLabel(n), depth, n.total, { bold: true, total: true });
      } else if (n.kind === 'account' && n.children?.length) {
        line(label(n), depth, n.amounts);
        walk(n.children, depth + 1, id);
        line(totalLabel(n), depth, n.total, { total: true });
      } else {
        line(label(n), depth, n.amounts, n.kind === 'account' ? {} : { bold: true, total: true, shade: n.kind === 'computed' });
      }
    }
  };
  walk(rows, 0, '');
  return out;
}
