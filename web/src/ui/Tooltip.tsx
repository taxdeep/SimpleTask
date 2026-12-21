import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type ReactElement,
} from 'react';
import { createPortal } from 'react-dom';

export type TooltipPlacement = 'top' | 'bottom' | 'right';

export interface TooltipProps {
  content: string;
  shortcut?: string;
  placement?: TooltipPlacement;
  tone?: 'default' | 'error';
  onKeyDown?: KeyboardEventHandler<HTMLSpanElement>;
  children: ReactElement;
}

// Gap between target and tooltip (components/06 C-TOOLTIP item 4 = --space-1).
const GAP = 4;

interface Pos {
  top: number;
  left: number;
  visibility: 'hidden' | 'visible';
}

/**
 * C-TOOLTIP. Portal tooltip; hover shows after 500ms, keyboard focus shows
 * immediately. The wrapper <span> listens for events so a disabled child
 * button can still surface its disabledReason (items 8, 13).
 */
export function Tooltip({
  content,
  shortcut,
  placement = 'top',
  tone = 'default',
  onKeyDown,
  children,
}: TooltipProps) {
  const id = useId();
  const targetRef = useRef<HTMLSpanElement>(null);
  const tipRef = useRef<HTMLDivElement>(null);
  const timer = useRef<number | null>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<Pos>({ top: 0, left: 0, visibility: 'hidden' });

  const clearTimer = useCallback(() => {
    if (timer.current !== null) {
      window.clearTimeout(timer.current);
      timer.current = null;
    }
  }, []);

  useEffect(() => clearTimer, [clearTimer]);

  const showNow = useCallback(() => {
    clearTimer();
    setOpen(true);
  }, [clearTimer]);

  const showDelayed = useCallback(() => {
    clearTimer();
    timer.current = window.setTimeout(() => setOpen(true), 500);
  }, [clearTimer]);

  const hide = useCallback(() => {
    clearTimer();
    setOpen(false);
  }, [clearTimer]);

  const reposition = useCallback(() => {
    const target = targetRef.current;
    const tip = tipRef.current;
    if (!target || !tip) return;
    const r = target.getBoundingClientRect();
    const w = tip.offsetWidth;
    const h = tip.offsetHeight;
    const vw = window.innerWidth;
    const vh = window.innerHeight;

    let side: TooltipPlacement | 'left' = placement;
    // Flip to the side with more room when the preferred side cannot fit.
    if (side === 'top' && r.top < h + GAP && vh - r.bottom > r.top) side = 'bottom';
    else if (side === 'bottom' && vh - r.bottom < h + GAP && r.top > vh - r.bottom) side = 'top';
    else if (side === 'right' && vw - r.right < w + GAP && r.left > vw - r.right) side = 'left';

    let top = 0;
    let left = 0;
    if (side === 'top') {
      left = r.left + r.width / 2 - w / 2;
      top = r.top - h - GAP;
    } else if (side === 'bottom') {
      left = r.left + r.width / 2 - w / 2;
      top = r.bottom + GAP;
    } else if (side === 'right') {
      left = r.right + GAP;
      top = r.top + r.height / 2 - h / 2;
    } else {
      left = r.left - w - GAP;
      top = r.top + r.height / 2 - h / 2;
    }
    // Keep the tooltip inside the viewport.
    left = Math.min(Math.max(left, 0), Math.max(vw - w, 0));
    top = Math.min(Math.max(top, 0), Math.max(vh - h, 0));
    setPos({ top, left, visibility: 'visible' });
  }, [placement]);

  useLayoutEffect(() => {
    if (!open) {
      setPos((p) => (p.visibility === 'hidden' ? p : { ...p, visibility: 'hidden' }));
      return;
    }
    setPos((p) => ({ ...p, visibility: 'hidden' }));
    reposition();
    window.addEventListener('scroll', reposition, true);
    window.addEventListener('resize', reposition);
    return () => {
      window.removeEventListener('scroll', reposition, true);
      window.removeEventListener('resize', reposition);
    };
  }, [open, reposition, content, shortcut]);

  return (
    <>
      <span
        ref={targetRef}
        className="ui-tooltip-target"
        aria-describedby={open ? id : undefined}
        onMouseEnter={showDelayed}
        onMouseLeave={hide}
        onMouseDown={hide}
        onFocus={showNow}
        onBlur={hide}
        onKeyDown={(e: KeyboardEvent<HTMLSpanElement>) => {
          onKeyDown?.(e);
          if (e.defaultPrevented) return;
          if (e.key === 'Escape') hide();
        }}
      >
        {children}
      </span>
      {open &&
        createPortal(
          <div
            ref={tipRef}
            id={id}
            role="tooltip"
            className={`ui-tooltip${tone === 'error' ? ' ui-tooltip--error' : ''}`}
            style={{ top: pos.top, left: pos.left, visibility: pos.visibility }}
          >
            <span>{content}</span>
            {shortcut && <span className="ui-tooltip-shortcut">{shortcut}</span>}
          </div>,
          document.body,
        )}
    </>
  );
}
