import { apiFetchJson } from './fetch.js';
import type { components } from './schema.gen.js';

// The Statistics page figures, computed in Go (#2320).
export type AnalyticsReport = components['schemas']['AnalyticsReport'];

export interface AnalyticsQuery {
  days: number;
  query: string;
  machine: number | null;
}

/** GET /api/analytics — one report for the period, search and machine. */
export function getAnalytics(q: AnalyticsQuery): Promise<AnalyticsReport> {
  const params = new URLSearchParams({ days: String(q.days) });
  const text = q.query.trim();
  if (text) params.set('q', text);
  if (q.machine !== null) params.set('machine', String(q.machine));
  const qs = params.toString();
  return apiFetchJson<AnalyticsReport>(`api/analytics?${qs}`);
}
