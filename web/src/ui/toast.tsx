import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { createPortal } from 'react-dom';
import { CheckCircle2, X } from 'lucide-react';
import { Button } from './Button';
import { IconButton } from './IconButton';
import { useLang } from '../lib/i18n';

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastOptions {
  action?: ToastAction;
}

interface ToastItem {
  id: number;
  text: string;
  action?: ToastAction;
}

/** C-TOAST · command-style API (components/06 item 12). Success only. */
const MAX_TOASTS = 3;
let items: ToastItem[] = [];
let seq = 0;
const listeners = new Set<() => void>();

function emit(): void {
  listeners.forEach((l) => l());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function getSnapshot(): ToastItem[] {
  return items;
}

function dismissToast(id: number): void {
  items = items.filter((item) => item.id !== id);
  emit();
}

export const toast = {
  success(text: string, options: ToastOptions = {}): void {
    const item: ToastItem = { id: ++seq, text, action: options.action };
    // Keep at most 3; the oldest is removed immediately when exceeded.
    items = [...items, item].slice(-MAX_TOASTS);
    emit();
  },
};

const TOAST_DURATION = 5000;

/** Single toast: 5s dwell, paused while hovered or focused inside (item 6). */
function ToastCard({ item }: { item: ToastItem }) {
  const { t } = useLang();
  const [shown, setShown] = useState(false);
  const remainingRef = useRef(TOAST_DURATION);
  const startRef = useRef(0);
  const timerRef = useRef<number | null>(null);

  const pause = () => {
    if (timerRef.current === null) return;
    clearTimeout(timerRef.current);
    timerRef.current = null;
    remainingRef.current = Math.max(0, remainingRef.current - (Date.now() - startRef.current));
  };

  const resume = () => {
    if (timerRef.current !== null || remainingRef.current <= 0 || !shown) return;
    startRef.current = Date.now();
    timerRef.current = window.setTimeout(() => setShown(false), remainingRef.current);
  };

  useEffect(() => {
    const raf = requestAnimationFrame(() => setShown(true));
    return () => cancelAnimationFrame(raf);
  }, []);

  useEffect(() => {
    if (shown) resume();
    return () => {
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
    // resume is stable per render; the timer is deliberately driven by `shown`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shown]);

  return (
    <div
      className={`ui-toast${shown ? ' is-open' : ''}`}
      role="status"
      aria-live="polite"
      onMouseEnter={pause}
      onMouseLeave={resume}
      onFocus={pause}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) resume();
      }}
      onTransitionEnd={(e) => {
        if (!shown && e.target === e.currentTarget && e.propertyName === 'opacity') dismissToast(item.id);
      }}
    >
      <CheckCircle2 className="ui-toast-icon" aria-hidden="true" />
      <span className="ui-toast-text">{item.text}</span>
      {item.action && (
        <Button variant="link" onClick={item.action.onClick}>{item.action.label}</Button>
      )}
      <IconButton icon={X} label={t('action.close')} onClick={() => setShown(false)} />
    </div>
  );
}

/** Host mounted once at the application root; portaled so a Dialog's `inert`
 *  background never blocks the toast's close button or optional action. */
export function ToastHost() {
  const current = useSyncExternalStore(subscribe, getSnapshot, () => []);
  if (!current.length) return null;
  return createPortal(
    <div className="ui-toast-stack">
      {current.map((item) => <ToastCard key={item.id} item={item} />)}
    </div>,
    document.body,
  );
}
