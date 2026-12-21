import { useCallback, type KeyboardEvent, type KeyboardEventHandler } from 'react';
import { useShortcut } from './shortcuts';

export interface TabItem {
  id: string;
  label: string;
  count?: number;
  disabled?: boolean;
}

export interface TabsProps {
  tabs: TabItem[];
  value: string;
  onChange: (id: string) => void;
  ariaLabel: string;
  onKeyDown?: KeyboardEventHandler<HTMLButtonElement>;
}

/** Stable panel id convention: pages render
 *  <div id={`ui-tabpanel-${tab.id}`} role="tabpanel" hidden={...}>.
 *  The spec's props omit children/panels, so the page owns panel lifetime. */
function panelId(tabId: string): string {
  return `ui-tabpanel-${tabId}`;
}

function TabShortcut({ index, enabled, onActivate }: { index: number; enabled: boolean; onActivate: () => void }) {
  useShortcut(`Alt+${index + 1}`, onActivate, { enabled });
  return null;
}

/** C-TABS (components/04). Roving tabindex: the whole tablist is one Tab stop. */
export function Tabs({ tabs, value, onChange, ariaLabel, onKeyDown }: TabsProps) {
  const selectedIndex = tabs.findIndex((tab) => tab.id === value && !tab.disabled);
  const fallbackIndex = tabs.findIndex((tab) => !tab.disabled);

  const activate = useCallback((index: number, focusPanel = false) => {
    const tab = tabs[index];
    if (!tab || tab.disabled) return;
    onChange(tab.id);
    if (focusPanel) {
      // UI-KEY-012: wait for React to reveal the already-mounted panel.
      requestAnimationFrame(() => {
        const panel = document.getElementById(panelId(tab.id));
        const target = panel?.querySelector<HTMLElement>(
          '[data-autofocus], [autofocus], input:not([disabled]), textarea:not([disabled]), select:not([disabled]), button:not([disabled]), [tabindex]:not([tabindex="-1"])',
        );
        target?.focus();
      });
    }
  }, [tabs, onChange]);

  const move = useCallback((from: number, delta: number) => {
    for (let step = 1; step <= tabs.length; step++) {
      const next = (from + delta * step + tabs.length) % tabs.length;
      if (!tabs[next].disabled) {
        activate(next);
        document.getElementById(`ui-tab-${tabs[next].id}`)?.focus();
        return;
      }
    }
  }, [tabs, activate]);

  function handleKey(e: KeyboardEvent<HTMLButtonElement>, index: number) {
    if (onKeyDown) onKeyDown(e);
    if (e.defaultPrevented) return;
    switch (e.key) {
      case 'ArrowLeft':
        e.preventDefault();
        move(index, -1);
        break;
      case 'ArrowRight':
        e.preventDefault();
        move(index, 1);
        break;
      case 'Home': {
        e.preventDefault();
        const first = tabs.findIndex((tab) => !tab.disabled);
        if (first >= 0) { activate(first); document.getElementById(`ui-tab-${tabs[first].id}`)?.focus(); }
        break;
      }
      case 'End': {
        e.preventDefault();
        for (let i = tabs.length - 1; i >= 0; i--) {
          if (!tabs[i].disabled) { activate(i); document.getElementById(`ui-tab-${tabs[i].id}`)?.focus(); break; }
        }
        break;
      }
      default:
        break;
    }
  }

  return (
    <>
      {/* UI-KEY-012 / item 8: Alt+1…Alt+9 activates tab N and focuses its panel. */}
      {tabs.map((tab, index) => (
        <TabShortcut
          key={tab.id}
          index={index}
          enabled={!tab.disabled}
          onActivate={() => activate(index, true)}
        />
      ))}
      <div className="ui-tabs" role="tablist" aria-label={ariaLabel}>
      {tabs.map((tab, index) => {
        const selected = tab.id === value && !tab.disabled;
        const tabStop = selected || (selectedIndex < 0 && index === fallbackIndex);
        return (
          <button
            key={tab.id}
            id={`ui-tab-${tab.id}`}
            type="button"
            role="tab"
            aria-selected={selected}
            aria-controls={panelId(tab.id)}
            tabIndex={tabStop ? 0 : -1}
            disabled={tab.disabled}
            className={`ui-tab${selected ? ' is-selected' : ''}`}
            onClick={() => activate(index)}
            onKeyDown={(e) => handleKey(e, index)}
          >
            <span className="ui-tab-label" data-label={tab.label}>{tab.label}</span>
            {tab.count !== undefined && <span className="ui-tab-count">{tab.count}</span>}
          </button>
        );
      })}
      </div>
    </>
  );
}
