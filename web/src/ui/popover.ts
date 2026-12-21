import { useLayoutEffect, useState, type RefObject } from 'react';

export interface PopoverPosition {
  top?: number;
  bottom?: number;
  left: number;
  width: number;
}

// Mirrors the constants in the existing Combobox.place() so extracted popovers
// behave identically to the legacy combo menu (UI-CMP-007).
const DEFAULT_MENU_HEIGHT = 220;
const GAP = 2;

/**
 * Compute fixed-position coordinates for a portal popover anchored to an
 * element. Flips above the anchor when the room below is smaller than the menu
 * height and the room above is larger — the same rule as Combobox.place().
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
  const left = align === 'end' ? r.right - width : r.left;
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
