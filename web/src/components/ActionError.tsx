import { useEffect, useRef } from 'react';
import { scrollBehavior } from '../lib/motion';

/**
 * What went wrong: under the page head, or above the buttons of a form. It is
 * brought into view, so an action far down a long list never fails unseen.
 */
export default function ActionError({ text, className = '' }: { text: string; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (text) ref.current?.scrollIntoView({ block: 'nearest', behavior: scrollBehavior() });
  }, [text]);
  return text ? <div ref={ref} className={`error action-error ${className}`.trim()} role="alert">{text}</div> : null;
}
