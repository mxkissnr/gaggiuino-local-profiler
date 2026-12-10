// The Analytics page's period + search filter. The page's figures, including
// the world map's, are computed in Go and served by GET /api/analytics
// (#2320, #2382).

// The Analytics page filter (#1467): the period (0 = whole history) and the
// free-text query, shared by the toolbar and every period-scoped builder.
export type AnalyticsDays = 7 | 30 | 90 | 0;
export interface AnalyticsPageFilter { days: AnalyticsDays; query: string }
