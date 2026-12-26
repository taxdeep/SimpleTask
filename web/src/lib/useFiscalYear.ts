import { useEffect, useState } from 'react';
import { myCompanies } from './api';
import { currentFiscalYear, todayStr } from './fiscalYear';

/**
 * Resolve the company's current accounting year from the backend's
 * fiscal_year_start, so reports and dates follow the accounting calendar
 * instead of a hard-coded 2026.
 */
export function useFiscalYear(companyID: string) {
  const [year, setYear] = useState(() => currentFiscalYear(undefined));
  const [today, setToday] = useState(() => todayStr());

  useEffect(() => {
    let alive = true;
    myCompanies()
      .then((r) => {
        if (!alive) return;
        const c = (r.companies ?? []).find((x) => x.ID === companyID);
        setYear(currentFiscalYear(c));
        setToday(todayStr());
      })
      // The year by the calendar stays, and every page shows the one it uses.
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [companyID]);

  return { year, today };
}
