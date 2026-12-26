import { useRef, type KeyboardEvent } from 'react';
import { Search, X } from 'lucide-react';
import { IconButton } from './IconButton';
import { useLang } from '../lib/i18n';
import type { UrlText } from '../lib/useUrlText';

export interface SearchBoxProps {
  /** From useUrlText / useListFilter. */
  box: UrlText;
  placeholder: string;
  ariaLabel?: string;
  /** Rows shown and rows in all, said beside the box while filtering. */
  shown?: number;
  total?: number;
}

/** C-SEARCHBOX (components/02): the filter above a list. Esc clears it. */
export function SearchBox({ box, placeholder, ariaLabel, shown, total }: SearchBoxProps) {
  const { t } = useLang();
  const inputRef = useRef<HTMLInputElement>(null);

  function clear() {
    box.set('');
    inputRef.current?.focus();
  }

  function handleKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.nativeEvent.isComposing) return;
    if (e.key === 'Escape' && box.input.value) {
      e.preventDefault();
      clear();
      return;
    }
    box.input.onKeyDown(e);
  }

  return (
    <div className="ui-searchbox-row">
      <div className="ui-searchbox">
        <Search className="ui-searchbox-icon" aria-hidden="true" />
        <input ref={inputRef} type="search" placeholder={placeholder} aria-label={ariaLabel ?? placeholder} autoComplete="off"
          {...box.input} onKeyDown={handleKey} />
        {box.input.value && <IconButton icon={X} label={t('search.clear')} onClick={clear} />}
      </div>
      {box.text && total !== undefined && (
        <span className="ui-searchbox-count" role="status">{shown} / {total}</span>
      )}
    </div>
  );
}
