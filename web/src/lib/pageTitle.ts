import { useEffect } from 'react';

const APP = 'Citus';

/**
 * The browser tab's title while a page is open. Browsers print it on top of
 * each page and suggest it as the PDF's file name.
 */
export function usePageTitle(...parts: (string | undefined)[]) {
  const title = parts.filter(Boolean).join(' · ') || APP;
  useEffect(() => {
    document.title = title;
    return () => {
      document.title = APP;
    };
  }, [title]);
}
