import { useLayoutEffect, useState, type RefObject } from 'react';

export interface PopoverPosition {
  top?: number;
  bottom?: number;
  left: number;
  width: number;
}

// Every popover is placed the same way (UI-CMP-007).
const DEFAULT_MENU_HEIGHT = 220;
const GAP = 2;

/**
 * Compute fixed-position coordinates for a portal popover anchored to an
 * element. Flips above the anchor when the room below is smaller than the menu
 * height and the room above is larger; stays inside the right edge.
 */
export function placePopover(
  anchor: HTMLElement,
  minWidth: number,
  menuHeight = DEFAULT_MENU_HEIGHT,
  align: 'start' | 'end' = 'start',
): PopoverPosition {
  const r = anchor.getBoundingClientRect();
  const below = window.innerHeight - r.bottom;
  const width = Math.max(r.width, minWidth);
  const left = Math.max(8, Math.min(align === 'end' ? r.right - width : r.left, window.innerWidth - width - 8));
  if (below < menuHeight && r.top > below) {
    return { bottom: window.innerHeight - r.top + GAP, left, width };
  }
  return { top: r.bottom + GAP, left, width };
}

/**
 * Keep a portal popover glued to its anchor while the page or a container
 * scrolls / resizes. Returns null while closed so no stale position is reused.
 */
export function usePopover(
  open: boolean,
  anchorRef: RefObject<HTMLElement | null>,
  minWidth: number,
  menuHeight = DEFAULT_MENU_HEIGHT,
  align: 'start' | 'end' = 'start',
): PopoverPosition | null {
  const [pos, setPos] = useState<PopoverPosition | null>(null);

  useLayoutEffect(() => {
    if (!open) return;
    const update = () => {
      const el = anchorRef.current;
      if (el) setPos(placePopover(el, minWidth, menuHeight, align));
    };
    update();
    window.addEventListener('scroll', update, true);
    window.addEventListener('resize', update);
    return () => {
      window.removeEventListener('scroll', update, true);
      window.removeEventListener('resize', update);
    };
  }, [open, anchorRef, minWidth, menuHeight, align]);

  return open ? pos : null;
}
