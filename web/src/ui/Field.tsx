import {
  cloneElement,
  isValidElement,
  useId,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type ReactElement,
  type ReactNode,
} from 'react';
import { Tooltip } from './Tooltip';

export type FieldWidth = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | 'fill';
export type FieldLayout = 'top' | 'left';

export interface FieldProps {
  label: string;
  required?: boolean;
  hint?: string;
  error?: string;
  layout: FieldLayout;
  width: FieldWidth;
  onKeyDown?: KeyboardEventHandler<HTMLElement>;
  children: ReactElement;
}

type ControlProps = {
  id?: string;
  invalid?: boolean;
  disabled?: boolean;
  readOnly?: boolean;
  onKeyDown?: KeyboardEventHandler<HTMLElement>;
};

/**
 * C-FIELD. Wraps a single control with label / hint / error and fixes its
 * width. The generated id and derived invalid state are injected into the
 * child so the label's htmlFor resolves and the control can paint Invalid.
 * top layout surfaces the error as a tooltip; left layout reserves a 16px
 * line so showing or clearing an error never shifts the form.
 */
export function Field({
  label,
  required = false,
  hint,
  error,
  layout,
  width,
  onKeyDown,
  children,
}: FieldProps) {
  const generatedId = useId();
  const childProps = isValidElement<ControlProps>(children) ? children.props : {};
  const id = childProps.id ?? generatedId;
  const invalid = Boolean(error) || Boolean(childProps.invalid);
  const disabled = Boolean(childProps.disabled);

  const childKeyDown = childProps.onKeyDown;
  const control = cloneElement(children as ReactElement<ControlProps>, {
    id,
    invalid,
    ...(onKeyDown || childKeyDown
      ? {
          onKeyDown: (e: KeyboardEvent<HTMLElement>) => {
            onKeyDown?.(e);
            if (!e.defaultPrevented) childKeyDown?.(e);
          },
        }
      : {}),
  });

  const cls = [
    'ui-field',
    `ui-field--${layout}`,
    `ui-field--w-${width}`,
    disabled ? 'is-disabled' : '',
  ]
    .filter(Boolean)
    .join(' ');

  const labelNode = (
    <label className="ui-field-label" htmlFor={id}>
      {label}
      {required && (
        <span className="ui-field-req" aria-hidden="true">
          *
        </span>
      )}
    </label>
  );

  if (layout === 'top') {
    return (
      <div className={cls}>
        {labelNode}
        <div className="ui-field-body">
          {error ? (
            <Tooltip content={error} tone="error" placement="top">
              {control}
            </Tooltip>
          ) : (
            control
          )}
        </div>
      </div>
    );
  }

  const message = error ?? hint ?? '';
  return (
    <div className={cls}>
      {labelNode}
      <div className="ui-field-body">
        {control}
        <div className="ui-field-msg" role={error ? 'alert' : undefined}>
          {message}
        </div>
      </div>
    </div>
  );
}

/** FormGrid — vertical stack of C-FIELD rows with the form row gap (03 §10). */
export function FormGrid({ children }: { children: ReactNode }) {
  return <div className="ui-formgrid">{children}</div>;
}
