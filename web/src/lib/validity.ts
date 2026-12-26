/**
 * Whether a date box on the page holds something that is not a date. The page
 * itself still has the last good date, so a screen that posts without a
 * <form> must ask before it does. (A <form> asks by itself.)
 */
export const hasBadDate = (): boolean => !!document.querySelector('.ui-datepicker[aria-invalid="true"]');
