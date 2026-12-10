import { describe, it, expect } from 'vitest';
import type { ShotRow } from '../public-src/views/analytics/shared.js';

// #2272: statistics read rows through the analytics shared accessors, which
// leave out the rows the server marks aborted. Same module-load stubs as the
// other analytics tests.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { _shots, _pageShots } = await import('../public-src/views/analytics/shared.js');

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

// The shot lists feed every statistics builder: the page counters, the charts
// and, since #2320, the Go facts. An aborted row must never reach them, not
// even as a neighbour a follow-up gap could be measured against.
describe('statistics shot lists leave aborted shots out (#2272)', () => {
  it('leaves aborted rows out of the statistics shot lists', () => {
    S.shots = rows;
    S.allShots = rows;
    // Shot 2 was aborted 10 s after shot 1; it must not become shot 1's
    // follow-up in the whole-history or the page list.
    expect(_shots().map(s => s.id)).toEqual([1, 3]);
    expect(_pageShots().map(s => s.id)).toEqual([1, 3]);
    expect(_shots().map(s => s.score)).toEqual([90, 80]);
    expect(_shots()).not.toContainEqual(expect.objectContaining({ aborted: true }));
  });
});

describe('statistics skip aborted shots (#2272)', () => {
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
});
