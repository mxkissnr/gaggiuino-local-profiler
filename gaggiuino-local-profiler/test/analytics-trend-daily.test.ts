import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
// load) and zrender's env detection wants a Node.js UA — the same stubs the
// other analytics tests use. trendDateTickLabels() and _trendAxisMin() are pure.
type Analytics = typeof import('../public-src/views/analytics.js');
let analytics: Analytics;
let trendDateTickLabels: Analytics['trendDateTickLabels'];
let trendAxisMin: Analytics['_trendAxisMin'];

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
    value: { calcShotScore: () => null, getShotData: () => ({}) },
    configurable: true, writable: true,
  });
  analytics = await import('../public-src/views/analytics.js');
  ({ trendDateTickLabels, _trendAxisMin: trendAxisMin } = analytics);
});

describe('trendDateTickLabels (#2201)', () => {
  it('draws each date once when a day has several shots', () => {
    expect(trendDateTickLabels(['01.11', '01.11', '02.11', '02.11', '02.11', '03.11'], 12))
      .toEqual(['01.11', '', '02.11', '', '', '03.11']);
    // Three shots on one day still leave a single label.
    expect(trendDateTickLabels(['01.11', '01.11', '01.11', '02.11'], 12))
      .toEqual(['01.11', '', '', '02.11']);
  });

  it('draws at most maxLabels dates, evenly spaced', () => {
    const labels = Array.from({ length: 30 }, (_, i) => `d${i + 1}`);
    const out = trendDateTickLabels(labels, 6);
    expect(out.filter(l => l !== '')).toHaveLength(6);
    out.forEach((l, i) => {
      if (l !== '') expect([0, 5, 10, 15, 20, 25]).toContain(i);
    });
  });

  it('keeps one entry per shot', () => {
    expect(trendDateTickLabels(['a', 'b'], 12)).toHaveLength(2);
    expect(trendDateTickLabels([], 6)).toEqual([]);
  });
});

// The card's cloud side is presentation only since #2320: the daily band, its
// seven-day window and the long-period choice come from the Go report
// (go/internal/analytics/trend_test.go). What stays in TypeScript is the tick
// thinning and the y-axis floor.
describe('trend card presentation (#2320)', () => {
  it('leaves the daily band and the long-period choice to the Go report', () => {
    const mod = analytics as unknown as Record<string, unknown>;
    expect(mod.trendDailyBand).toBeUndefined();
    expect(mod.isLongTrendPeriod).toBeUndefined();
  });

  it('floors the y axis five points under the lowest daily minimum', () => {
    expect(trendAxisMin([12, 40, 33])).toBe(5);
    expect(trendAxisMin([100])).toBe(95);
    expect(trendAxisMin([3])).toBe(0);
    expect(trendAxisMin([])).toBe(0);
  });
});
