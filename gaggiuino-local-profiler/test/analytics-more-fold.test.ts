import { describe, it, expect, beforeAll, vi } from 'vitest';
import type { AnalyticsReport } from '../public-src/api/analytics.js';

// _rebuildMore() gates the folded builders on the Go report's summary (#2320),
// so the empty-filter case is pinned against a stubbed report rather than a
// hand-passed boolean only.
const reportState = vi.hoisted(() => ({ current: null as AnalyticsReport | null }));
vi.mock('../public-src/api/analytics.js', () => ({
  getAnalytics: vi.fn(() => Promise.resolve(reportState.current)),
}));

function report(shots: number): AnalyticsReport {
  return {
    summary: { shots, avgScore: null, delta: null, trendWarning: null },
    trend: { long: false, avg: null, points: [], days: [] },
    recipe: { dose: null, yield: null, ratio: null, ratioShots: 0, time: null, grindMin: null, grindMax: null },
    beans: [],
    dialin: [],
    profiles: [],
    grinders: [],
    baskets: [],
    puckScreens: [],
    machines: [],
    doseBins: [],
    ratioBins: [],
    hours: [],
    heatmap: [],
    calendar: {
      today: '2026-05-20',
      days: [],
      stats: { current: 0, longest: null, busiest: null, perfect: 0, perfectShare: 0 },
    },
    facts: [],
    worldMap: { countries: [], points: [] },
  };
}

// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
// load) and its charts read window.calcShotScore at runtime — the same minimal
// window stub as the other analytics tests. shouldBuildAnalyticsMore() is pure,
// so the lazy fold's "closed → skip, first open → build" contract is pinned
// without a DOM.
type Analytics = typeof import('../public-src/views/analytics.js');
let shouldBuildAnalyticsMore: Analytics['shouldBuildAnalyticsMore'];
let countVisibleMoreSections: Analytics['countVisibleMoreSections'];
let _analyticsReport: typeof import('../public-src/views/analytics/shared.js')['_analyticsReport'];
let loadAnalyticsReport: typeof import('../public-src/views/analytics/shared.js')['loadAnalyticsReport'];

beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en', userAgent: 'Node.js' },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'window', {
    value: {
      calcShotScore: () => null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  ({ shouldBuildAnalyticsMore, countVisibleMoreSections } = await import('../public-src/views/analytics.js'));
  ({ _analyticsReport, loadAnalyticsReport } = await import('../public-src/views/analytics/shared.js'));
});

describe('"More insights" fold (#1467)', () => {
  it('skips the folded builders while the fold is closed', () => {
    expect(shouldBuildAnalyticsMore(false, false)).toBe(false);
  });

  it('runs them once the fold is opened', () => {
    expect(shouldBuildAnalyticsMore(true, false)).toBe(true);
  });

  it('skips them while the filter has no shots, even with the fold open', async () => {
    expect(shouldBuildAnalyticsMore(true, true)).toBe(false);

    // The empty test _rebuildMore() evaluates: the report's counted shots.
    reportState.current = report(0);
    await loadAnalyticsReport();
    expect((_analyticsReport()?.summary.shots ?? 0) === 0).toBe(true);
    expect(shouldBuildAnalyticsMore(true, (_analyticsReport()?.summary.shots ?? 0) === 0)).toBe(false);

    // A report with shots flips the same decision while the fold stays open.
    reportState.current = report(3);
    await loadAnalyticsReport();
    expect(shouldBuildAnalyticsMore(true, (_analyticsReport()?.summary.shots ?? 0) === 0)).toBe(true);
  });
});

describe('"More insights" visible section counter (#1467 review)', () => {
  const fold = [
    { id: 'profile', periodHidden: false },
    { id: 'machineComparisonCard', periodHidden: false },
  ];

  it('drops the machine comparison while only one machine exists', () => {
    expect(countVisibleMoreSections(fold, 1)).toBe(1);
  });

  it('keeps the machine comparison once a second machine exists', () => {
    expect(countVisibleMoreSections(fold, 2)).toBe(2);
  });

  it('drops the period-bound sections hidden by an empty filter', () => {
    expect(countVisibleMoreSections([{ id: 'profile', periodHidden: true }], 1)).toBe(0);
  });
});
