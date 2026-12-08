import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
// load) and zrender's env detection wants a Node.js UA — the same stubs the
// other analytics tests use. trendDateTickLabels() is pure.
type Analytics = typeof import('../public-src/views/analytics.js');
let trendDateTickLabels: Analytics['trendDateTickLabels'];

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
  ({ trendDateTickLabels } = await import('../public-src/views/analytics.js'));
});

describe('trendDateTickLabels (#2201)', () => {
  it('draws each date once when a day has several shots', () => {
    expect(trendDateTickLabels(['01.11', '01.11', '02.11', '02.11', '02.11', '03.11'], 12))
      .toEqual(['01.11', '', '02.11', '', '', '03.11']);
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
