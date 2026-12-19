import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts's import chain reads localStorage/navigator at module load and
// zrender's env detection wants a Node.js UA (same stubs as
// analytics-calendar-stats.test.ts). _trendAxisMin() itself is pure.
//
// The recipe rows are no longer computed here (#2320): the averages and the
// grind range come from the Go report, asserted in trend_test.go's recipe
// cases, and their rendering in analytics-period-counters.test.ts.
type Analytics = typeof import('../public-src/views/analytics.js');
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
  ({ _trendAxisMin: trendAxisMin } = await import('../public-src/views/analytics.js'));
});

describe('_trendAxisMin (#1467)', () => {
  it('drops 5 below the minimum and floors to a multiple of 5', () => {
    expect(trendAxisMin([79, 95])).toBe(70);
    expect(trendAxisMin([96])).toBe(90);
    expect(trendAxisMin([70])).toBe(65);
  });

  it('never goes below 0', () => {
    expect(trendAxisMin([3])).toBe(0);
  });

  it('stays at 0 for an empty window', () => {
    expect(trendAxisMin([])).toBe(0);
  });
});
