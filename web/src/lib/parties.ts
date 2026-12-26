import { request } from './api';
import type { Mod } from './docs';
import type { Party } from './types';

/**
 * Customers and vendors as their pages show them. The two mirror each other,
 * so the pages are written once, for a side: ar = customers, ap = vendors.
 */
export const PARTY_KIND = { ar: 'customer', ap: 'vendor' } as const;
const COLLECTION = { ar: 'customers', ap: 'vendors' } as const;

/** The list's page, or with an ID that party's. */
export const partyPath = (companyID: string, mod: Mod, id = '') => `/c/${companyID}/${COLLECTION[mod]}${id && `/${id}`}`;

/** An amount in one currency. */
export interface PartyTotal {
  currency: string;
  balance: string;
  overdue: string;
}

/** What a party owes, or is owed. Negative: paid ahead. */
interface Standing extends PartyTotal {
  /** Payments and credits not applied to a document yet. */
  unallocated: string;
  /** Null: no limit. */
  credit_limit: string | null;
  /** The same in currencies other than the party's own. */
  others: PartyTotal[];
}

export interface PartyRow extends Standing {
  id: string;
  type: Party['type'];
  name: string;
  contact_name: string;
  email: string;
  phone: string;
  is_active: boolean;
  payment_terms_days: number | null;
  address: string;
  shipping_address: string;
  tax_reg_no: string;
  notes: string;
}

export interface PartyPage {
  items: PartyRow[];
  next_cursor: string | null;
  total_count: number;
  totals: PartyTotal[];
  status_counts: Record<string, number>;
}

export interface PartySummary extends Standing {
  /** The limit less the balance. */
  available_credit: string | null;
  /** The first day of the fiscal year, and sales or purchases since. */
  ytd_from: string;
  ytd_sales: string;
  last_payment_date: string | null;
}

/** A page of the list with its filters (empty ones are dropped). */
export function pageParties(companyID: string, mod: Mod, q: Record<string, string | number>): Promise<PartyPage> {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== '') p.set(k, String(v));
  return request(`/c/${companyID}/${mod}/${COLLECTION[mod]}?${p}`);
}

export const partySummary = (companyID: string, mod: Mod, id: string): Promise<PartySummary> =>
  request(`/c/${companyID}/${mod}/${COLLECTION[mod]}/${id}/summary`);

/** One party, active or not. */
export const getParty = (companyID: string, id: string): Promise<Party> => request(`/c/${companyID}/parties/${id}`);

export const activateParty = (companyID: string, id: string): Promise<Party> =>
  request(`/c/${companyID}/parties/${id}/activate`, { method: 'POST' });
