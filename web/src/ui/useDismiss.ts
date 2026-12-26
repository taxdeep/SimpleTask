import { useEffect, useRef, type RefObject } from 'react';

/** What can take focus inside the trigger's own element. */
const FOCUSABLE = 'button, a[href], input, [tabindex]';

/**
 * Closing a menu or panel, the same way everywhere: a press outside closes it
 * and leaves focus where the user pressed; Esc closes it and puts focus back
 * on the trigger. `refs[0]` is the trigger, or a box whose first control is
 * the trigger; the others are the parts that are drawn elsewhere (portals).
 *
 * The keys are heard on the document, after the menu's own handlers, so Esc
 * works wherever focus is; a handler that used Esc itself calls preventDefault.
 */
export function useDismiss(open: boolean, refs: RefObject<HTMLElement | null>[], onClose: () => void): void {
  const now = useRef({ refs, onClose });
  now.current = { refs, onClose };

  useEffect(() => {
    if (!open) return;
    const press = (e: PointerEvent) => {
      const at = e.target as Node;
      if (!now.current.refs.some((r) => r.current?.contains(at))) now.current.onClose();
    };
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return;
      e.preventDefault();
      const box = now.current.refs[0].current;
      now.current.onClose();
      (box?.matches(FOCUSABLE) ? box : box?.querySelector<HTMLElement>(FOCUSABLE))?.focus();
    };
    document.addEventListener('pointerdown', press);
    document.addEventListener('keydown', key);
    return () => {
      document.removeEventListener('pointerdown', press);
      document.removeEventListener('keydown', key);
    };
  }, [open]);
}
