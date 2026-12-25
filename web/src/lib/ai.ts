import { json, request } from './api';
import type { TKey } from './i18n';

// AI (modules/ai): which models serve what is up to system administrators; a
// company turns AI on, feature by feature, and limits it.

export interface AIModelName { provider: string; host: string; model: string; vision: boolean | null }

export interface AIUsage {
  purpose: string;
  provider: string;
  model: string;
  calls: number;
  failed: number;
  input_tokens: number;
  output_tokens: number;
  /** null: a price is not known. */
  cost_usd: number | null;
}

export interface AISettings { enabled: boolean; monthly_tokens: number; features_off: string[] }

export interface AIOverview extends AISettings {
  used_tokens: number;
  /** What uses AI, and the models it is sent to: the first, then the backup. */
  features: { id: string; purposes: { id: string; models: AIModelName[] }[] }[];
  usage: AIUsage[];
}

export interface AIModel {
  id: string;
  name: string;
  /** Reads pictures; null: not tested yet. */
  vision: boolean | null;
  /** US dollars per million tokens. */
  price_in: number | null;
  price_out: number | null;
  tested_at: string;
}

export interface AIProvider { id: string; name: string; base_url: string; has_key: boolean; key_last4: string; models: AIModel[] }

/** The model of a purpose; "default" is for those without one of their own. */
export interface AIChoice { purpose: string; feature: string; pictures: boolean; model_id: string; backup_id: string }

export interface AIConfig {
  providers: AIProvider[];
  purposes: AIChoice[];
  /** The model of the server's environment (AI_*), used while there is no default. */
  server: AIModelName | null;
  /** The server can encrypt keys (CITUS_FIELD_KEY). */
  can_store: boolean;
}

export interface AITest { model: string; vision: boolean; millis: number }

export interface AICompanyUsage {
  company_id: string;
  name: string;
  enabled: boolean;
  monthly_tokens: number;
  used_tokens: number;
  usage: AIUsage[];
}

export const aiOverview = (c: string): Promise<AIOverview> => request(`/c/${c}/ai`);
export const saveAISettings = (c: string, s: AISettings): Promise<AIOverview> => request(`/c/${c}/ai`, json('PUT', s));

export const aiConfig = (): Promise<AIConfig> => request('/admin/ai');
/** key left out: the stored one stays. */
export const saveAIProvider = (id: string, p: { name: string; base_url: string; key?: string }): Promise<AIConfig> =>
  request(`/admin/ai/providers${id && `/${id}`}`, json(id ? 'PUT' : 'POST', p));
export const deleteAIProvider = (id: string): Promise<AIConfig> => request(`/admin/ai/providers/${id}`, { method: 'DELETE' });
export const offeredModels = (id: string): Promise<string[]> => request(`/admin/ai/providers/${id}/models`);
export const saveAIModel = (id: string, m: { provider_id?: string; name?: string; price_in: number | null; price_out: number | null }): Promise<AIConfig> =>
  request(`/admin/ai/models${id && `/${id}`}`, json(id ? 'PUT' : 'POST', m));
export const deleteAIModel = (id: string): Promise<AIConfig> => request(`/admin/ai/models/${id}`, { method: 'DELETE' });
/** id "": the server's own model. */
export const testAIModel = (id: string): Promise<AITest> => request(id ? `/admin/ai/models/${id}/test` : '/admin/ai/test', { method: 'POST' });
export const chooseAIModels = (list: Pick<AIChoice, 'purpose' | 'model_id' | 'backup_id'>[]): Promise<AIConfig> =>
  request('/admin/ai/purposes', json('PUT', list));
export const aiUsageOfAll = (): Promise<AICompanyUsage[]> => request('/admin/ai/usage');

/** The name of a feature or purpose a module registered, or what a feature sends. */
export const aiName = (t: (k: TKey) => string, kind: 'feature' | 'purpose' | 'about', id: string) => {
  const key = `ai.${kind}.${id}`;
  const s = t(key as TKey);
  return s === key ? id : s;
};

export const tokens = (n: number) => n.toLocaleString('en-US');

/** What the calls cost, as far as the prices are known. */
export function usd(list: AIUsage[]): string {
  const known = list.filter((u) => u.cost_usd !== null);
  if (known.length === 0) return '';
  const sum = known.reduce((s, u) => s + (u.cost_usd ?? 0), 0);
  return `${known.length < list.length ? '> ' : '≈ '}US$${sum.toFixed(sum > 0 && sum < 0.1 ? 4 : 2)}`;
}
