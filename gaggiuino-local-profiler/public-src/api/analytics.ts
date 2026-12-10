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

// The Dial-In page, decided in Go (#2382).
export type DialinPage = components['schemas']['AnalyticsDialinPage'];
export type DialinRow = DialinPage['shots'][number];
export type DialinVerdict = DialinPage['verdict'];

export interface DialinQuery {
  bean: string;
  n: number;
  machine: number | null;
}

/** GET /api/analytics/dialin — the shown bean, its newest shots and the verdict. */
export function getDialinPage(q: DialinQuery): Promise<DialinPage> {
  const params = new URLSearchParams({ n: String(q.n) });
  if (q.bean) params.set('bean', q.bean);
  if (q.machine !== null) params.set('machine', String(q.machine));
  const qs = params.toString();
  return apiFetchJson<DialinPage>(`api/analytics/dialin?${qs}`);
}

// The library bean comparison, computed in Go (#2382).
export type BeanComparison = components['schemas']['AnalyticsBeanComparison'];
export type CompareSide = BeanComparison['a'];

/** GET /api/analytics/bean-compare — two library beans side by side. */
export function getBeanComparison(q: { a: number; b: number; machine: number | null }): Promise<BeanComparison> {
  const params = new URLSearchParams({ a: String(q.a), b: String(q.b) });
  if (q.machine !== null) params.set('machine', String(q.machine));
  const qs = params.toString();
  return apiFetchJson<BeanComparison>(`api/analytics/bean-compare?${qs}`);
}

// A library bean's star rating for the bean card, computed in Go (#2389).
export type BeanRating = components['schemas']['AnalyticsBeanRating'];

/** GET /api/analytics/bean-rating — one library bean's star rating. */
export function getBeanRating(q: { bean: number; machine: number | null }): Promise<BeanRating> {
  const params = new URLSearchParams({ bean: String(q.bean) });
  if (q.machine !== null) params.set('machine', String(q.machine));
  const qs = params.toString();
  return apiFetchJson<BeanRating>(`api/analytics/bean-rating?${qs}`);
}
