import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts's import chain reads localStorage/navigator at module load and
// zrender's env detection wants a Node.js UA (same stubs as
// analytics-new-charts.test.ts). _renderStreaks() itself is pure.
type Analytics = typeof import('../public-src/views/analytics.js');
let renderStreaks: Analytics['_renderStreaks'];
type State = typeof import('../public-src/state/index.js');
let S: State['S'];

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
  ({ _renderStreaks: renderStreaks } = await import('../public-src/views/analytics.js'));
  ({ S } = await import('../public-src/state/index.js'));
  S.currentLang = 'en';
});

describe('_renderStreaks (#1467)', () => {
  it('shows the day count exactly once for a 15-day run', () => {
    const markup = renderStreaks(
      {
        current: 15,
        longest: { len: 12, start: '2026-05-01', end: '2026-05-12' },
        busiest: { day: '2026-05-12', count: 3 },
        perfect: 0,
        perfectShare: 0,
      },
      'en',
    );
    expect(markup.split('15')).toHaveLength(2); // "15" once -> one split point
  });
});
