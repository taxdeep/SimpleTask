import { useId, type ReactNode } from 'react';

export type PanelPadding = 'default' | 'none';

export interface PanelProps {
  title?: string;
  actions?: ReactNode;
  padding: PanelPadding;
  fill?: boolean;
  children: ReactNode;
}

/** C-PANEL (components/05, UI-LAYOUT-063). Bordered, never shadowed. */
export function Panel({ title, actions, padding, fill = false, children }: PanelProps) {
  const titleId = useId();
  return (
    <section
      className={`ui-panel ui-panel--${padding}${fill ? ' ui-panel--fill' : ''}`}
      aria-labelledby={title ? titleId : undefined}
    >
      {title && (
        <div className="ui-panel-header">
          <h2 id={titleId} className="ui-panel-title">{title}</h2>
          {actions && <div className="ui-panel-actions">{actions}</div>}
        </div>
      )}
      <div className="ui-panel-body">{children}</div>
    </section>
  );
}
