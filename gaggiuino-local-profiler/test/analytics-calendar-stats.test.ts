import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts's import chain reads localStorage/navigator at module load and
// zrender's env detection wants a Node.js UA (same stubs as
// analytics-new-charts.test.ts). _renderStreaks() itself is pure.
type Analytics = typeof import('../public-src/views/analytics.js');
let renderStreaks: Analytics['_renderStreaks'];
type State = typeof import('../public-src/state/index.js');
let S: State['S'];
type Calendar = typeof import('../public-src/views/analytics/calendar.js');
let calendarDaySub: Calendar['_calendarDaySub'];
let calendarNeighbours: Calendar['_calendarNeighbours'];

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
    value: {},
    configurable: true, writable: true,
  });
  ({ _renderStreaks: renderStreaks } = await import('../public-src/views/analytics.js'));
  ({ S } = await import('../public-src/state/index.js'));
  ({ _calendarDaySub: calendarDaySub, _calendarNeighbours: calendarNeighbours } = await import('../public-src/views/analytics/calendar.js'));
  S.currentLang = 'en';
});

describe('_renderStreaks (#1467)', () => {
  // The figures come from the Go report (#2320): the view only draws what the
  // stats object carries, so these cases pin the report shape it reads.
  const stats = {
    current: 15,
    longest: { len: 12, start: '2026-05-01', end: '2026-05-12' },
    busiest: { day: '2026-05-12', count: 3 },
    perfect: 1,
    perfectShare: 25,
  };

  it('shows the day count exactly once for a 15-day run', (): void => {
    const markup = renderStreaks(stats, 'en');
    expect(markup.split('15')).toHaveLength(2); // "15" once -> one split point
  });

  it('draws the four figures from the numbers the report carries', (): void => {
    const markup = renderStreaks(stats, 'en');
    expect(markup.split('cal-fig ')).toHaveLength(5); // four figures
    expect(markup).toContain('>15<span class="cal-fig-unit">days</span>');
    expect(markup).toContain('>12<span class="cal-fig-unit">days</span>');
    expect(markup).toContain('>3<span class="cal-fig-unit">shots</span>');
    expect(markup).toContain('>1<span class="cal-fig-unit">shot</span>');
  });

  it('labels the longest run, the busiest day and the perfect share', (): void => {
    const markup = renderStreaks(stats, 'en');
    expect(markup).toContain('Longest streak, ');
    expect(markup).toContain('Busiest day, ');
    expect(markup).toContain('Perfect shots, 25% of all shots');
  });

  it('falls back to the singular unit for a one-day run and a one-shot day', (): void => {
    const markup = renderStreaks(
      {
        current: 1,
        longest: { len: 1, start: '2026-05-19', end: '2026-05-19' },
        busiest: { day: '2026-05-19', count: 1 },
        perfect: 1,
        perfectShare: 100,
      },
      'en',
    );
    expect(markup).toContain('>1<span class="cal-fig-unit">day</span>');
    expect(markup).toContain('>1<span class="cal-fig-unit">shot</span>');
    expect(markup).toContain('Perfect shots, 100% of all shots');
  });

  it('names both ends of the longest run and the busiest day from the report', (): void => {
    const markup = renderStreaks(stats, 'en');
    // Both run dates and the busiest day are rendered, not just the lengths.
    expect(markup).toMatch(/Longest streak, .+ to .+/);
    expect(markup).toMatch(/Busiest day, .+/);
  });

  it('draws zeros with no runs, no busiest day and no perfect shot', (): void => {
    const markup = renderStreaks(
      { current: 0, longest: null, busiest: null, perfect: 0, perfectShare: 0 },
      'en',
    );
    expect(markup.split('cal-fig ')).toHaveLength(5);
    expect(markup).not.toContain('Longest streak, ');
    expect(markup).not.toContain('Busiest day, ');
    expect(markup).toContain('Perfect shots, 0% of all shots');
    expect(markup.split('>0<span class="cal-fig-unit">')).toHaveLength(5); // four zero figures
  });
});

describe('_calendarDaySub (#2485)', () => {
  it('uses the report count and average, not the loaded shots', (): void => {
    expect(calendarDaySub({ date: '2026-05-12', count: 4, avgScore: 81, perfect: false, shotIds: [1] })).toBe('4 shots · Ø 81');
  });

  it('leaves the average out without a scored shot', (): void => {
    expect(calendarDaySub({ date: '2026-05-12', count: 2, avgScore: null, perfect: false, shotIds: [1, 2] })).toBe('2 shots');
  });

  it('falls back to zero for a day missing from the report', (): void => {
    expect(calendarDaySub(undefined)).toBe('0 shots');
  });
});

describe('_calendarNeighbours (#2619)', () => {
  const days = [{ date: '2025-12-30' }, { date: '2026-01-02' }, { date: '2026-01-05' }];

  it('skips days without shots, across the year change', (): void => {
    expect(calendarNeighbours(days, '2026-01-02')).toEqual({ prev: '2025-12-30', next: '2026-01-05' });
  });

  it('has no step past either end', (): void => {
    expect(calendarNeighbours(days, '2025-12-30')).toEqual({ prev: null, next: '2026-01-02' });
    expect(calendarNeighbours(days, '2026-01-05')).toEqual({ prev: '2026-01-02', next: null });
  });

  it('works for a day that is not in the report', (): void => {
    expect(calendarNeighbours(days, '2026-01-03')).toEqual({ prev: '2026-01-02', next: '2026-01-05' });
    expect(calendarNeighbours([], '2026-01-03')).toEqual({ prev: null, next: null });
  });
});
