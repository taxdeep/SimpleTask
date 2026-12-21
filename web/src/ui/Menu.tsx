import {
  cloneElement,
  isValidElement,
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type ReactElement,
  type RefObject,
} from 'react';
import { createPortal } from 'react-dom';
import { Check, type LucideIcon } from 'lucide-react';
import { usePopover } from './popover';

export interface MenuItem {
  id: string;
  label: string;
  icon?: LucideIcon;
  shortcut?: string;
  danger?: boolean;
  disabled?: boolean;
  disabledReason?: string;
  checked?: boolean;
  onSelect: () => void;
}

export type MenuEntry = MenuItem | 'separator';

export interface MenuProps {
  trigger: ReactElement;
  items: MenuEntry[];
  align?: 'start' | 'end';
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
}

const MENU_MIN_WIDTH = 160;

function isSelectable(entry: MenuEntry): entry is MenuItem {
  return entry !== 'separator' && !entry.disabled;
}

/**
 * C-MENU. Portal menu with roving highlight via aria-activedescendant (DOM
 * focus stays on the menu container). Empty / all-disabled menus render no
 * trigger (item 13). Up/Down on the trigger opens the menu via the trigger's
 * own onKeyDown (now exposed by C-BUTTON / C-ICONBUTTON); no wrapper key
 * capture is used.
 */
export function Menu({ trigger, items, align = 'start', onKeyDown }: MenuProps) {
  const [open, setOpen] = useState(false);
  const [activeId, setActiveId] = useState<string | null>(null);
  const menuId = useId();
  const anchorRef = useRef<HTMLSpanElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const pos = usePopover(open, anchorRef as RefObject<HTMLElement>, MENU_MIN_WIDTH, undefined, align);

  const enabledIndexes = items
    .map((entry, index) => (isSelectable(entry) ? index : -1))
    .filter((index) => index >= 0);
  const hasEnabled = enabledIndexes.length > 0;

  const close = (restoreFocus: boolean) => {
    setOpen(false);
    setActiveId(null);
    if (restoreFocus) anchorRef.current?.querySelector<HTMLElement>('button,[tabindex]')?.focus();
  };

  const openAt = (index: number) => {
    setActiveId(items[index] && isSelectable(items[index]) ? (items[index] as MenuItem).id : null);
    setOpen(true);
  };

  // Move highlight to the first enabled item once the portal mounts.
  useEffect(() => {
    if (!open) return;
    menuRef.current?.focus();
    if (activeId === null && enabledIndexes.length) setActiveId((items[enabledIndexes[0]] as MenuItem).id);
  }, [open]);

  // Close on outside pointer-down.
  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (anchorRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      close(false);
    };
    document.addEventListener('pointerdown', onDown);
    return () => document.removeEventListener('pointerdown', onDown);
  }, [open]);

  const move = (delta: number) => {
    if (!enabledIndexes.length) return;
    const current = items.findIndex((entry) => typeof entry !== 'string' && entry.id === activeId);
    const at = current < 0 ? 0 : enabledIndexes.indexOf(current);
    const next = (at + delta + enabledIndexes.length) % enabledIndexes.length;
    setActiveId((items[enabledIndexes[next]] as MenuItem).id);
  };

  const jumpToLetter = (key: string) => {
    const found = items
      .filter(isSelectable)
      .find((entry) => entry.label.toLowerCase().startsWith(key.toLowerCase()));
    if (found) setActiveId(found.id);
  };

  const handleMenuKey = (e: KeyboardEvent<HTMLDivElement>) => {
    onKeyDown?.(e);
    if (e.defaultPrevented) return;
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        move(1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        move(-1);
        break;
      case 'Home':
        e.preventDefault();
        if (enabledIndexes.length) setActiveId((items[enabledIndexes[0]] as MenuItem).id);
        break;
      case 'End':
        e.preventDefault();
        if (enabledIndexes.length) setActiveId((items[enabledIndexes[enabledIndexes.length - 1]] as MenuItem).id);
        break;
      case 'Enter':
      case ' ': {
        e.preventDefault();
        const entry = items.find((item) => item !== 'separator' && item.id === activeId);
        if (entry && isSelectable(entry)) {
          entry.onSelect();
          close(true);
        }
        break;
      }
      case 'Escape':
        e.preventDefault();
        close(true);
        break;
      case 'Tab':
        close(false);
        break;
      default:
        if (/^[a-zA-Z]$/.test(e.key)) jumpToLetter(e.key);
    }
  };

  // Signature matches the onKeyDown exposed by C-BUTTON / C-ICONBUTTON. The
  // trigger may already have its own onKeyDown; chain it so nothing is lost.
  const handleTriggerKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (open) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      openAt(e.key === 'ArrowDown' ? enabledIndexes[0] : enabledIndexes[enabledIndexes.length - 1]);
    }
  };

  if (!hasEnabled) return null;

  const triggerNode = isValidElement(trigger)
    ? cloneElement(trigger as ReactElement<Record<string, unknown>>, {
        'aria-haspopup': 'menu',
        'aria-expanded': open,
        onKeyDown: (e: KeyboardEvent<HTMLButtonElement>) => {
          const own = (trigger.props as Record<string, unknown>).onKeyDown as
            | ((e: KeyboardEvent<HTMLButtonElement>) => void)
            | undefined;
          if (own) own(e);
          handleTriggerKey(e);
        },
      })
    : trigger;

  return (
    <>
      <span
        ref={anchorRef}
        className="ui-menu-anchor"
        onClick={() => (open ? close(false) : openAt(enabledIndexes[0]))}
      >
        {triggerNode}
      </span>
      {open && pos && createPortal(
        <div
          ref={menuRef}
          id={menuId}
          className="ui-menu"
          role="menu"
          tabIndex={-1}
          aria-activedescendant={activeId ? `${menuId}-${activeId}` : undefined}
          onKeyDown={handleMenuKey}
          style={{
            position: 'fixed',
            top: pos.top,
            bottom: pos.bottom,
            left: pos.left,
            width: pos.width,
          }}
        >
          {items.map((entry, index) => {
            if (entry === 'separator') {
              return <div key={`sep-${index}`} className="ui-menu-separator" role="separator" />;
            }
            const Icon = entry.icon;
            const cls = [
              'ui-menu-item',
              entry.id === activeId ? 'is-active' : '',
              entry.danger ? 'is-danger' : '',
              entry.disabled ? 'is-disabled' : '',
            ]
              .filter(Boolean)
              .join(' ');
            return (
              <div
                key={entry.id}
                id={`${menuId}-${entry.id}`}
                className={cls}
                role={entry.checked !== undefined ? 'menuitemradio' : 'menuitem'}
                aria-checked={entry.checked}
                aria-disabled={entry.disabled || undefined}
                onMouseEnter={() => {
                  if (isSelectable(entry)) setActiveId(entry.id);
                }}
                onClick={() => {
                  if (!isSelectable(entry)) return;
                  entry.onSelect();
                  close(true);
                }}
              >
                {entry.checked !== undefined && (
                  <span className="ui-menu-check">{entry.checked ? <Check /> : null}</span>
                )}
                {Icon && (
                  <span className="ui-menu-icon" aria-hidden="true">
                    <Icon />
                  </span>
                )}
                <span className="ui-menu-label">{entry.label}</span>
                {entry.shortcut && <span className="ui-menu-shortcut">{entry.shortcut}</span>}
              </div>
            );
          })}
        </div>,
        document.body,
      )}
    </>
  );
}
