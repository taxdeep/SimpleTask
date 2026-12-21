import { useMemo, type KeyboardEventHandler } from 'react';
import { useLang } from '../../lib/i18n';
import { partyOptions } from '../../lib/partyLabel';
import type { Party } from '../../lib/types';
import { Combobox } from '../Combobox';

export interface PartySelectorProps {
  value: string;
  onChange: (value: string) => void;
  /** Customers or vendors loaded by the page. */
  parties: Party[];
  /** Empty option label; defaults to the shared "select" placeholder. */
  emptyLabel?: string;
  required?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  inGrid?: boolean;
  ariaLabel?: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
}

const MENU_MIN_WIDTH = 320;

/**
 * C-CUSTOMER / C-VENDOR. Both are the same C-COMBOBOX wrapper over
 * `partyOptions`; they differ only in which party list the page passes in and
 * the empty-state text. Value is the party id. A `both` contact carries the
 * localised "customer + vendor" marker in its label.
 */
export function PartySelector({
  value,
  onChange,
  parties,
  emptyLabel,
  required = false,
  readOnly = false,
  disabled = false,
  invalid = false,
  inGrid = false,
  ariaLabel,
  onKeyDown,
}: PartySelectorProps) {
  const { t } = useLang();
  const opts = useMemo(() => partyOptions(parties, t('party.bothMark')), [parties, t]);
  return (
    <Combobox
      value={value}
      onChange={onChange}
      options={opts}
      emptyLabel={emptyLabel ?? t('party.select')}
      required={required}
      readOnly={readOnly}
      disabled={disabled}
      invalid={invalid}
      inGrid={inGrid}
      ariaLabel={ariaLabel}
      onKeyDown={onKeyDown}
      menuMinWidth={MENU_MIN_WIDTH}
      emptyText={t('ui.sel.noCustomers')}
    />
  );
}
