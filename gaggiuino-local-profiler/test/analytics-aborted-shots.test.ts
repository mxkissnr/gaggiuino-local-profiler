import { describe, it, expect } from 'vitest';
import type { ShotRow } from '../public-src/views/analytics/shared.js';
import type { FactShot } from '../public-src/views/analytics-facts.js';

// #2272: statistics read rows through the analytics shared accessors, which
// leave out the rows the server marks aborted. Same module-load stubs as the
// other analytics tests.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { _shots, _pageShots } = await import('../public-src/views/analytics/shared.js');
const { computeFacts } = await import('../public-src/views/analytics-facts.js');

const scoreOf = (s: FactShot): number | null => {
  const value = s.score;
  return typeof value === 'number' ? value : null;
};

const now = Math.floor(Date.now() / 1000);
// Shot 1 to shot 3 is 100 s; the aborted shot 2 sits 10 s after shot 1.
const rows: ShotRow[] = [
  { id: 1, timestamp: now - 400, score: 90 },
  { id: 2, timestamp: now - 390, score: null, aborted: true },
  { id: 3, timestamp: now - 300, score: 80 },
];

describe('statistics skip date-unknown shots (#2278)', () => {
  it('leaves date-unknown rows out of the statistics shot lists', () => {
    const rowsWithUndated: ShotRow[] = [
      { id: 7, timestamp: now - 200, score: 85 },
      { id: 8, timestamp: 16, score: 70, dateUnknown: true },
    ];
    S.shots = rowsWithUndated;
    S.allShots = rowsWithUndated;
    expect(_shots().map(s => s.id)).toEqual([7]);
    expect(_pageShots().map(s => s.id)).toEqual([7]);
  });

  it('keeps the date-unknown row out of the whole-history list too, not just the page list', () => {
    // The machine comparison and the lifetime facts used to read the separate
    // _allShots() list; it is gone (#2320) and _shots() is now the single
    // whole-history source, so the date-unknown rule must hold there as well.
    const rowsWithUndated: ShotRow[] = [
      { id: 7, timestamp: now - 200 * 86400, score: 85 },
      { id: 8, timestamp: 16, score: 70, dateUnknown: true },
    ];
    S.shots = rowsWithUndated;
    // The 30-day page filter drops the old-but-dated shot, while the
    // whole-history accessor keeps it; the date-unknown row is what both drop.
    expect(_shots().map(s => s.id)).toEqual([7]);
    expect(_pageShots().map(s => s.id)).toEqual([]);
  });
});

describe('statistics skip aborted shots (#2272)', () => {
  it('leaves aborted rows out of the statistics shot lists', () => {
    S.shots = rows;
    S.allShots = rows;
    expect(_shots().map(s => s.id)).toEqual([1, 3]);
    expect(_pageShots().map(s => s.id)).toEqual([1, 3]);
  });

  it('leaves aborted rows out of the whole-history list as well', () => {
    // Same reason as the date-unknown case: _shots() replaced _allShots() as
    // the whole-history source, so it owes the same aborted-row guarantee.
    const oldRows: ShotRow[] = [
      { id: 20, timestamp: now - 400000, score: 88 },
      { id: 21, timestamp: now - 399990, score: null, aborted: true },
    ];
    S.shots = oldRows;
    expect(_shots().map(s => s.id)).toEqual([20]);
  });

  it('returns the same array while the rows do not change', () => {
    S.shots = rows;
    expect(_shots()).toBe(_shots());
  });

  it('keeps the row array itself when nothing is aborted', () => {
    const clean: ShotRow[] = [{ id: 4, timestamp: now - 60 }];
    S.shots = clean;
    expect(_shots()).toBe(clean);
  });

  it('measures the fastest follow-up between real shots only', () => {
    // computeFacts() returns [] below three facts, so the history carries a few
    // one-shot facts (first hundred, total yield, longest shot) beside the gap.
    const history: ShotRow[] = [
      { id: 10, timestamp: now - 100000, score: 100, weight: 20000, duration: 700 },
      ...rows,
    ];
    S.shots = history;
    const facts = computeFacts(_shots(), scoreOf, 'en-US');
    const refill = facts.find(f => f.id === 'quick_refill');
    expect(refill?.rows ?? []).toContainEqual(['analytics_fact_row_gap', '100 s']);
  });
});
