import { Fragment, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { useLang } from '../lib/i18n';
import { usePopover } from '../ui/popover';

export interface CompareOption {
  id: string;
  label: string;
  /** The dates it covers, or what the percentage is of. */
  hint?: string;
  disabled?: boolean;
  /** Extra columns to tick once the option is chosen. */
  extras?: { id: string; label: string }[];
}

/**
 * "Compare to", after QuickBooks Online's: any number of earlier periods and
 * percentage columns, in two groups. A chosen period offers its $ and %
 * change underneath. The list stays open while choosing.
 */
export default function CompareMenu({ groups, value, onChange }: {
  groups: { title: string; options: CompareOption[] }[];
  value: string[];
  onChange: (v: string[]) => void;
}) {
  const { t } = useLang();
  const [open, setOpen] = useState(false);
  const anchor = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const pos = usePopover(open, anchor, 270, 440);
  const all = groups.flatMap((g) => g.options);
  const known = new Set(all.flatMap((o) => [o.id, ...(o.extras ?? []).map((x) => x.id)]));
  const chosen = all.filter((o) => value.includes(o.id) && !o.disabled);

  useEffect(() => {
    if (!open) return;
    const outside = (e: MouseEvent) => {
      const at = e.target as Node;
      if (!anchor.current?.contains(at) && !panel.current?.contains(at)) setOpen(false);
    };
    document.addEventListener('mousedown', outside);
    return () => document.removeEventListener('mousedown', outside);
  }, [open]);
  const placed = open && !!pos;
  useEffect(() => {
    if (placed) panel.current?.querySelector<HTMLElement>('button:not(:disabled)')?.focus();
  }, [placed]);

  const add = (id: string) => onChange([...value.filter((v) => known.has(v)), id]);
  /** Untick an option, and with it the extras it offered. */
  const remove = (id: string, extras: { id: string }[] = []) =>
    onChange(value.filter((v) => known.has(v) && v !== id && !extras.some((x) => x.id === v)));

  function close() {
    setOpen(false);
    anchor.current?.focus();
  }
  function move(step: number) {
    const items = [...(panel.current?.querySelectorAll<HTMLElement>('button:not(:disabled)') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    items[(at + step + items.length) % items.length]?.focus();
  }

  return (
    <>
      <button ref={anchor} type="button" className="ui-select cmp-trigger" aria-haspopup="menu" aria-expanded={open}
        aria-label={t('report.compare')} title={chosen.map((o) => o.label).join(', ') || undefined}
        onClick={() => setOpen((o) => !o)}>
        <span className={chosen.length ? '' : 'muted'}>{chosen.map((o) => o.label).join(', ') || t('report.cmp.none')}</span>
        <ChevronDown size={14} aria-hidden />
      </button>
      {open && pos && createPortal(
        <div ref={panel} className="cmp-panel" role="menu" aria-label={t('report.compare')}
          style={{ top: pos.top, bottom: pos.bottom, left: Math.min(pos.left, window.innerWidth - pos.width - 8), minWidth: pos.width }}
          onKeyDown={(e) => {
            if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); close(); }
            if (e.key === 'ArrowDown') { e.preventDefault(); move(1); }
            if (e.key === 'ArrowUp') { e.preventDefault(); move(-1); }
          }}>
          {groups.map((g) => (
            <div key={g.title} className="cmp-group" role="group" aria-label={g.title}>
              <div className="cmp-title">{g.title}</div>
              {g.options.map((o) => {
                const on = value.includes(o.id) && !o.disabled;
                return (
                  <Fragment key={o.id}>
                    <button type="button" role="menuitemcheckbox" aria-checked={on} disabled={o.disabled}
                      onClick={() => (on ? remove(o.id, o.extras) : add(o.id))}>
                      <span className="cmp-check">{on && <Check size={14} aria-hidden />}</span>
                      <span>{o.label}{o.hint && <small>{o.hint}</small>}</span>
                    </button>
                    {on && o.extras && (
                      <div className="cmp-extras" role="group" aria-label={o.label}>
                        {o.extras.map((x) => {
                          const ticked = value.includes(x.id);
                          return (
                            <button key={x.id} type="button" role="menuitemcheckbox" aria-checked={ticked}
                              onClick={() => (ticked ? remove(x.id) : add(x.id))}>
                              <span className="cmp-box">{ticked && <Check size={12} strokeWidth={3} aria-hidden />}</span>
                              {x.label}
                            </button>
                          );
                        })}
                      </div>
                    )}
                  </Fragment>
                );
              })}
            </div>
          ))}
          {chosen.length > 0 && (
            <button type="button" className="cmp-clear" onClick={() => { onChange([]); close(); }}>{t('report.cmp.clear')}</button>
          )}
        </div>,
        document.body,
      )}
    </>
  );
}
