/** Input attributes that keep password managers from putting their button in a business field. */
export const NO_AUTOFILL = {
  'data-lpignore': 'true',
  'data-1p-ignore': 'true',
  'data-bwignore': 'true',
  'data-form-type': 'other',
} as const;
