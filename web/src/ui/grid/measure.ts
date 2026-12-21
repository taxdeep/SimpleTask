import { Fragment, isValidElement, type ReactNode } from 'react';
import type { DataGridColumn } from '../DataGrid';

/** Text carried by a rendered cell, including intrinsic wrappers and fragments. */
export function nodeText(node: ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') return String(node);
  if (Array.isArray(node)) return node.map(nodeText).join('');
  if (isValidElement<{ children?: ReactNode }>(node)) {
    if (node.type === Fragment) return nodeText(node.props.children);
    if (typeof node.type === 'string') return nodeText(node.props.children);
  }
  return '';
}

export interface MoneyMeasureOptions {
  context: CanvasRenderingContext2D;
  cellPadding: number;
}

/**
 * UI-GRID-009: measure every formatted money value once per dataset. Rendering
 * stays in React; this pass only reads the text returned by column renderers.
 */
export function measureMoneyColumns<T>(
  columns: DataGridColumn<T>[],
  rows: T[],
  { context, cellPadding }: MoneyMeasureOptions,
): Record<string, number> {
  const widths: Record<string, number> = {};
  for (const column of columns) {
    if (column.type !== 'money') continue;
    let textWidth = 0;
    for (const row of rows) {
      const text = nodeText(column.render(row));
      if (!text) continue;
      textWidth = Math.max(textWidth, context.measureText(text).width);
    }
    const needed = Math.ceil(textWidth + cellPadding * 2);
    if (needed > column.width) widths[column.id] = needed;
  }
  return widths;
}
