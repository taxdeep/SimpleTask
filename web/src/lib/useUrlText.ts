import { useEffect, useRef, useState, type ChangeEvent, type CompositionEvent, type KeyboardEvent, type RefObject } from 'react';
import { useSearchParams } from 'react-router-dom';
import { scrollBehavior } from './motion';

export interface UrlText {
  /** What the address says: fetch by this. */
  q: string;
  /** What is typed so far, without a word still being composed: filter rows in memory by this. */
  text: string;
  /** Give the box another text at once, e.g. '' from a "clear" button. */
  set: (value: string) => void;
  /** For the <input>. */
  input: {
    value: string;
    onChange: (e: ChangeEvent<HTMLInputElement>) => void;
    onCompositionStart: () => void;
    onCompositionEnd: (e: CompositionEvent<HTMLInputElement>) => void;
    onBlur: () => void;
    onKeyDown: (e: KeyboardEvent<HTMLInputElement>) => void;
  };
}

/**
 * A search text kept in the address (`?q=`), so the global search can link to a
 * filtered list and Back restores it.
 *
 * The box has its own state and the address follows after a pause. Bound to
 * the address directly, a box loses characters and its cursor, because the
 * router applies a change of address later than the keystroke, and it breaks
 * an input method in the middle of a word.
 */
export function useUrlText(param = 'q', delay = 200): UrlText {
  const [params, setParams] = useSearchParams();
  const q = params.get(param) ?? '';
  const [typed, setTyped] = useState(q);
  const [text, setText] = useState(q);
  const composing = useRef(false);
  const timer = useRef(0);
  /** Texts sent to the address and not seen there yet. */
  const sent = useRef<string[]>([]);
  // The latest setter: it starts from the address as it is then, not as it was when typing began.
  const latest = useRef({ q, setParams });
  latest.current = { q, setParams };

  function write(value: string) {
    clearTimeout(timer.current);
    if (value === (sent.current.at(-1) ?? latest.current.q)) return;
    sent.current.push(value);
    latest.current.setParams((prev) => {
      const next = new URLSearchParams(prev);
      if (value) next.set(param, value);
      else next.delete(param);
      return next;
    }, { replace: true });
  }

  // The address changed: by this box, or from outside (a link, Back).
  useEffect(() => {
    const mine = sent.current.indexOf(q);
    if (mine >= 0) {
      sent.current.splice(0, mine + 1);
      return;
    }
    sent.current = [];
    clearTimeout(timer.current);
    setTyped(q);
    setText(q);
  }, [q]);
  useEffect(() => () => clearTimeout(timer.current), []);

  function later(value: string) {
    setText(value);
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => write(value), delay);
  }

  return {
    q,
    text,
    set: (value) => {
      setTyped(value);
      setText(value);
      write(value);
    },
    input: {
      value: typed,
      onChange: (e) => {
        setTyped(e.target.value);
        if (!composing.current) later(e.target.value);
      },
      onCompositionStart: () => {
        composing.current = true;
        clearTimeout(timer.current);
      },
      onCompositionEnd: (e) => {
        composing.current = false;
        setTyped(e.currentTarget.value);
        later(e.currentTarget.value);
      },
      // Leaving the box, or Enter: no need to wait any longer.
      onBlur: () => { if (!composing.current) write(typed); },
      onKeyDown: (e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) write(typed); },
    },
  };
}

/**
 * The filter above a list. When it is set from outside (the global search),
 * the list, which may sit below a form, is scrolled into view; typing in the
 * filter itself does not scroll.
 */
export function useListFilter<T extends HTMLElement = HTMLElement>(): [UrlText, RefObject<T | null>] {
  const box = useUrlText();
  const ref = useRef<T | null>(null);
  useEffect(() => {
    if (!box.q || document.activeElement?.closest('.ui-searchbox')) return;
    ref.current?.scrollIntoView({ behavior: scrollBehavior(), block: 'start' });
  }, [box.q]);
  return [box, ref];
}
