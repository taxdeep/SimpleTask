import { useEffect, useState } from 'react';
import { myCompanies } from './api';
import type { Company } from './types';

/**
 * The company with this ID from the user's companies. `loaded` turns true
 * once the list has been fetched (or failed), so callers that depend on the
 * company's settings (fiscal year start) wait for it once.
 */
export function useCompany(companyID: string): { company?: Company; loaded: boolean } {
  const [state, setState] = useState<{ company?: Company; loaded: boolean }>({ loaded: false });
  useEffect(() => {
    let alive = true;
    setState({ loaded: false });
    myCompanies()
      .then((r) => {
        if (alive) setState({ company: (r.companies ?? []).find((c) => c.ID === companyID), loaded: true });
      })
      .catch(() => {
        if (alive) setState({ loaded: true });
      });
    return () => {
      alive = false;
    };
  }, [companyID]);
  return state;
}
