import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import { Button } from './Button';
import { IconButton } from './IconButton';
import { useLang } from '../lib/i18n';
import { popShortcutScope, pushShortcutScope } from './shortcuts';

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl';

export interface DialogPrimary {
  label: string;
  onClick: () => void;
  loading?: boolean;
  variant?: 'primary' | 'danger';
}

export interface DialogProps {
  open: boolean;
  title: string;
  size?: DialogSize;
  onClose: () => void;
  primary: DialogPrimary;
  cancelLabel?: string;
  /** A second action, between Cancel and the primary button. */
  secondary?: { label: string; onClick: () => void };
  dangerLeft?: { label: string; onClick: () => void };
  busy?: boolean;
  error?: string;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
  children: ReactNode;
}

const FOCUSABLE =
  'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** A portal-opened floating layer still belongs to the open menu family. */
function hasOpenMenu(): boolean {
  return !!document.querySelector('[role="menu"], [role="listbox"]');
}

function isSingleLineInput(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target.tagName === 'SELECT') return true;
  if (target.tagName !== 'INPUT') return false;
  // Checkboxes / radios / buttons are not single-line text controls.
  const type = (target as HTMLInputElement).type;
  return !['checkbox', 'radio', 'button', 'submit', 'reset', 'file', 'range', 'color'].includes(type);
}

/**
 * C-DIALOG (components/06). Modal small form / lookup. Portal → overlay →
 * role="dialog" → header / scrollable body / footer. Focus is trapped inside
 * and restored to the trigger on close; the page behind is set `inert`.
 * Global shortcuts are suppressed while open (UI-KEY-005) via the scope API.
 */
export function Dialog({
  open,
  title,
  size = 'md',
  onClose,
  primary,
  cancelLabel,
  secondary,
  dangerLeft,
  busy = false,
  error,
  onKeyDown,
  children,
}: DialogProps) {
  const { t } = useLang();
  const titleId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLElement | null>(null);
  const [mounted, setMounted] = useState(open);
  const [shown, setShown] = useState(false);

  // Enter / exit are opacity-only transitions (item 6, --motion-fast).
  useEffect(() => {
    if (open) {
      setMounted(true);
      const raf = requestAnimationFrame(() => setShown(true));
      return () => cancelAnimationFrame(raf);
    }
    setShown(false);
    return undefined;
  }, [open]);

  // Focus, inert background and shortcut scope follow `open` (not `mounted`),
  // so focus returns to the trigger immediately when the dialog is dismissed.
  useEffect(() => {
    if (!open) return;
    triggerRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    pushShortcutScope();

    const root = document.getElementById('root');
    root?.setAttribute('inert', '');

    return () => {
      popShortcutScope();
      root?.removeAttribute('inert');
      const trigger = triggerRef.current;
      if (trigger && trigger.isConnected) trigger.focus();
      else {
        // The trigger disappeared: fall back to the page's initial focus target.
        document.getElementById('root')?.querySelector<HTMLElement>(FOCUSABLE)?.focus();
      }
    };
  }, [open]);

  // Item 9: first editable field, else the primary button. Runs once the
  // dialog is rendered: on a first open it is not in the DOM yet when the
  // effect above runs, and focus would stay on the (inert) page.
  useEffect(() => {
    if (!open || !mounted) return;
    const field = dialogRef.current?.querySelector<HTMLElement>(
      'input:not([disabled]):not([readonly]), textarea:not([disabled]):not([readonly]), select:not([disabled]), [contenteditable="true"]',
    );
    const fallback = dialogRef.current?.querySelectorAll<HTMLElement>('.ui-dialog-footer-right button');
    (field ?? (fallback && fallback[fallback.length - 1]))?.focus();
  }, [open, mounted]);

  // Item 6: while busy, fields are read-only (not disabled, UI-CMP-005).
  useEffect(() => {
    if (!open || !mounted) return;
    const controls = Array.from(
      dialogRef.current?.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>(
        'input, textarea',
      ) ?? [],
    );
    if (!busy) return;
    const previous = controls.map((el) => el.readOnly);
    controls.forEach((el) => { el.readOnly = true; });
    return () => controls.forEach((el, i) => { el.readOnly = previous[i]; });
  }, [open, mounted, busy]);

  // Item 10: when a backend error surfaces, focus the first invalid field.
  useEffect(() => {
    if (!open || !error) return;
    dialogRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [open, error]);

  const handleKeyDown = useCallback((e: KeyboardEvent<HTMLDivElement>) => {
    // Caller handler first; defaultPrevented short-circuits internal logic.
    if (onKeyDown) onKeyDown(e);
    if (e.defaultPrevented) return;

    if (e.key === 'Tab') {
      const items = Array.from(dialogRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])
        .filter((el) => el.offsetParent !== null || el === document.activeElement);
      if (!items.length) return;
      const first = items[0];
      const last = items[items.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (e.shiftKey && active === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && active === last) {
        e.preventDefault();
        first.focus();
      }
      return;
    }

    if (e.key === 'Escape') {
      // An open menu inside the dialog consumes Esc first (item 8).
      if (hasOpenMenu()) return;
      e.preventDefault();
      onClose();
      return;
    }

    if (e.key === 'Enter' && (e.ctrlKey || isSingleLineInput(e.target))) {
      e.preventDefault();
      primary.onClick();
    }
  }, [onKeyDown, onClose, primary]);

  if (!mounted) return null;

  return createPortal(
    <div
      className={`ui-dialog-overlay${shown ? ' is-open' : ''}`}
      onTransitionEnd={(e) => {
        if (!shown && e.target === e.currentTarget && e.propertyName === 'opacity') setMounted(false);
      }}
    >
      <div
        ref={dialogRef}
        className={`ui-dialog ui-dialog--${size}${busy ? ' is-busy' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-busy={busy || undefined}
        onKeyDown={handleKeyDown}
      >
        <div className="ui-dialog-header">
          <h2 id={titleId} className="ui-dialog-title">{title}</h2>
          <IconButton icon={X} label={t('action.close')} disabled={busy} onClick={onClose} />
        </div>
        <form
          className="ui-dialog-body"
          onSubmit={(e) => { e.preventDefault(); primary.onClick(); }}
        >
          {error && <div className="ui-dialog-error" role="alert">{error}</div>}
          {children}
        </form>
        <div className="ui-dialog-footer">
          <div className="ui-dialog-footer-left">
            {dangerLeft && (
              <Button variant="danger-ghost" disabled={busy} onClick={dangerLeft.onClick}>
                {dangerLeft.label}
              </Button>
            )}
          </div>
          <div className="ui-dialog-footer-right">
            <Button variant="secondary" disabled={busy} onClick={onClose}>
              {cancelLabel ?? t('common.cancel')}
            </Button>
            {secondary && (
              <Button variant="secondary" disabled={busy} onClick={secondary.onClick}>
                {secondary.label}
              </Button>
            )}
            <Button
              variant={primary.variant ?? 'primary'}
              loading={busy || primary.loading}
              onClick={primary.onClick}
            >
              {primary.label}
            </Button>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}
