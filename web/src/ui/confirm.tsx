import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type KeyboardEventHandler,
} from 'react';
import { createPortal } from 'react-dom';
import { Button } from './Button';
import { useLang } from '../lib/i18n';
import { popShortcutScope, pushShortcutScope } from './shortcuts';

export interface ConfirmOptions {
  title: string;
  body?: string;
  /** Figures to check before going on, one per row under the body. */
  facts?: [string, string][];
  confirmLabel: string;
  danger?: boolean;
}

interface ConfirmRequest extends ConfirmOptions {
  id: number;
  resolve: (value: boolean) => void;
}

/** C-CONFIRM · command-style API (components/06 item 12). */
let current: ConfirmRequest | null = null;
let seq = 0;
const listeners = new Set<() => void>();

function emit(): void {
  listeners.forEach((l) => l());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function getSnapshot(): ConfirmRequest | null {
  return current;
}

function settle(value: boolean): void {
  const req = current;
  current = null;
  emit();
  req?.resolve(value);
}

export function confirm(options: ConfirmOptions): Promise<boolean> {
  return new Promise<boolean>((resolve) => {
    // At most one Confirm at a time (item 13 allows it above a Dialog).
    if (current) current.resolve(false);
    current = { ...options, id: ++seq, resolve };
    emit();
  });
}

const FOCUSABLE =
  'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

export interface ConfirmHostProps {
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
}

/**
 * Host mounted once at the application root. Renders into document.body so it
 * stays interactive while the page behind a Dialog is `inert`.
 */
export function ConfirmHost({ onKeyDown }: ConfirmHostProps) {
  const req = useSyncExternalStore(subscribe, getSnapshot, () => null);
  const { t } = useLang();
  const titleId = useId();
  const bodyId = useId();
  const factsId = useId();
  const boxRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLElement | null>(null);
  const [rendered, setRendered] = useState<ConfirmRequest | null>(req);
  const [shown, setShown] = useState(false);

  useEffect(() => {
    if (req) {
      setRendered(req);
      const raf = requestAnimationFrame(() => setShown(true));
      return () => cancelAnimationFrame(raf);
    }
    setShown(false);
    return undefined;
  }, [req]);

  useEffect(() => {
    if (!req) return;
    triggerRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    pushShortcutScope();
    const root = document.getElementById('root');
    const addedInert = !!root && !root.hasAttribute('inert');
    if (addedInert) root!.setAttribute('inert', '');

    return () => {
      popShortcutScope();
      if (addedInert) root?.removeAttribute('inert');
      const trigger = triggerRef.current;
      if (trigger && trigger.isConnected) trigger.focus();
      else document.getElementById('root')?.querySelector<HTMLElement>(FOCUSABLE)?.focus();
    };
  }, [req]);

  // Item 8/9: danger → focus Cancel; otherwise focus the confirm button.
  // Runs once the request is rendered: on a first open the dialog is not in
  // the DOM yet when the effect above runs, and focus would stay on the
  // (inert) page, out of reach of Escape and Tab.
  useEffect(() => {
    if (!req || rendered !== req) return;
    const buttons = boxRef.current?.querySelectorAll<HTMLElement>('.ui-confirm-footer button');
    const target = req.danger ? buttons?.[0] : buttons?.[buttons.length - 1];
    target?.focus();
  }, [req, rendered]);

  const handleKeyDown = useCallback((e: KeyboardEvent<HTMLDivElement>) => {
    if (onKeyDown) onKeyDown(e);
    if (e.defaultPrevented) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      settle(false);
      return;
    }
    // Enter must target the focused button (item 8): leave it to the native
    // button behaviour, only keep focus inside the alertdialog.
    if (e.key === 'Tab') {
      const items = Array.from(boxRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? []);
      if (!items.length) return;
      const first = items[0];
      const last = items[items.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (e.shiftKey && active === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && active === last) { e.preventDefault(); first.focus(); }
    }
  }, [onKeyDown]);

  if (!rendered) return null;

  return createPortal(
    <div
      className={`ui-dialog-overlay ui-confirm-overlay${shown ? ' is-open' : ''}`}
      onTransitionEnd={(e) => {
        if (!shown && e.target === e.currentTarget && e.propertyName === 'opacity') setRendered(null);
      }}
    >
      <div
        ref={boxRef}
        className="ui-dialog ui-dialog--sm ui-confirm"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={[rendered.body && bodyId, rendered.facts && factsId].filter(Boolean).join(' ') || undefined}
        onKeyDown={handleKeyDown}
      >
        <div className="ui-confirm-body">
          <h2 id={titleId} className="ui-confirm-title">{rendered.title}</h2>
          {rendered.body && <p id={bodyId} className="ui-confirm-text">{rendered.body}</p>}
          {rendered.facts && (
            <dl id={factsId} className="ui-confirm-facts">
              {rendered.facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
            </dl>
          )}
        </div>
        <div className="ui-dialog-footer ui-confirm-footer">
          <div className="ui-dialog-footer-right">
            <Button variant="secondary" onClick={() => settle(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              variant={rendered.danger ? 'danger' : 'primary'}
              onClick={() => settle(true)}
            >
              {rendered.confirmLabel}
            </Button>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}
