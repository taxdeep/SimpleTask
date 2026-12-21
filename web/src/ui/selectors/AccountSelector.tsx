import { useMemo, type KeyboardEventHandler } from 'react';
import { useLang } from '../../lib/i18n';
import { accountOptions } from '../../lib/partyLabel';
import type { BalanceRow } from '../../lib/types';
import type { ComboOption } from '../Combobox';
import { Combobox } from '../Combobox';

export interface AccountSelectorProps {
  value: string;
  onChange: (value: string) => void;
  /** Rows from the chart of accounts. Data is loaded by the page, not here. */
  accounts: Pick<BalanceRow, 'AccountCode' | 'AccountName' | 'AccountType' | 'Computed'>[];
  /** Or pre-built options when the page has already constructed them. */
  options?: ComboOption[];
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
 * C-ACCOUNT. Thin C-COMBOBOX wrapper for posting GL accounts. Value is the
 * account code; `accountOptions` filters out derived `Computed` rows. The
 * page loads and memoises the rows once and shares them across all grid rows.
 */
export function AccountSelector({
  value,
  onChange,
  accounts,
  options,
  required = false,
  readOnly = false,
  disabled = false,
  invalid = false,
  inGrid = false,
  ariaLabel,
  onKeyDown,
}: AccountSelectorProps) {
  const { t } = useLang();
  const opts = useMemo(() => options ?? accountOptions(accounts), [options, accounts]);
  return (
    <Combobox
      value={value}
      onChange={onChange}
      options={opts}
      required={required}
      readOnly={readOnly}
      disabled={disabled}
      invalid={invalid}
      inGrid={inGrid}
      ariaLabel={ariaLabel}
      onKeyDown={onKeyDown}
      menuMinWidth={MENU_MIN_WIDTH}
      emptyText={t('ui.sel.noAccounts')}
    />
  );
}
