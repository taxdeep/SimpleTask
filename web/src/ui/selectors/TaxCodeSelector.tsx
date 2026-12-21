import { useMemo, type KeyboardEventHandler } from 'react';
import { useLang } from '../../lib/i18n';
import { taxOptions } from '../../lib/partyLabel';
import type { TaxCode } from '../../lib/api';
import { Combobox } from '../Combobox';

export interface TaxCodeSelectorProps {
  value: string;
  onChange: (value: string) => void;
  /** Tax codes loaded by the page. */
  codes: TaxCode[];
  required?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  inGrid?: boolean;
  ariaLabel?: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
}

const MENU_MIN_WIDTH = 280;

/**
 * C-TAX. Thin C-COMBOBOX wrapper over `taxOptions`. Value is the tax code;
 * an empty value means "no tax" (the leading emptyLabel option).
 */
export function TaxCodeSelector({
  value,
  onChange,
  codes,
  required = false,
  readOnly = false,
  disabled = false,
  invalid = false,
  inGrid = false,
  ariaLabel,
  onKeyDown,
}: TaxCodeSelectorProps) {
  const { t } = useLang();
  const opts = useMemo(() => taxOptions(codes), [codes]);
  return (
    <Combobox
      value={value}
      onChange={onChange}
      options={opts}
      emptyLabel={t('doc.noTax')}
      required={required}
      readOnly={readOnly}
      disabled={disabled}
      invalid={invalid}
      inGrid={inGrid}
      ariaLabel={ariaLabel}
      onKeyDown={onKeyDown}
      menuMinWidth={MENU_MIN_WIDTH}
      emptyText={t('ui.sel.noTaxCodes')}
    />
  );
}
