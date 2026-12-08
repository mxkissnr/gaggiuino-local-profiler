import type { ShotMeta } from '../state/index.js';

// The Analytics page's period + search filter and the pure filter behind it.
// The page's figures are computed in Go and served by GET /api/analytics
// (#2320); only the filter that the browser shot list still needs lives here.

// Same metadata-only shot view as views/analytics.ts's ShotRow: only the
// annotation's coffee and the profile name are read here.
export interface SummaryShot extends ShotMeta {
  profileName?: string | null;
  profile?: { name?: string | null } | null;
  // `| undefined` mirrors views/analytics.ts's ShotAnnotation so its ShotRow
  // stays assignable here under exactOptionalPropertyTypes.
  annotation?: { coffee?: string | null | undefined } | null;
}

const DAY_MS = 86400000;

// The Analytics page filter (#1467): the period (0 = whole history) and the
// free-text query, shared by the toolbar and every period-scoped builder.
export type AnalyticsDays = 7 | 30 | 90 | 0;
export interface AnalyticsPageFilter { days: AnalyticsDays; query: string }

// Pure period + query filter shared by views/analytics.ts's _pageShots() and
// the tests. Keeps shots from the last `days` days (rolling, local wall-clock)
// matching `query` as a case-insensitive substring of the bean name
// (annotation.coffee) or the profile name. Future-dated shots are dropped.
export function filterAnalyticsShots<T extends SummaryShot>(
  shots: readonly T[],
  filter: AnalyticsPageFilter,
  nowMs: number,
  profileNameOf: (shot: T) => string,
): T[] {
  const q = String(filter.query ?? '').trim().toLowerCase();
  const start = filter.days > 0 ? nowMs - filter.days * DAY_MS : null;
  return shots.filter(s => {
    const ms = s.timestamp * 1000;
    if (ms > nowMs) return false;
    if (start !== null && ms < start) return false;
    if (!q) return true;
    if (String(s.annotation?.coffee ?? '').toLowerCase().includes(q)) return true;
    return profileNameOf(s).toLowerCase().includes(q);
  });
}
