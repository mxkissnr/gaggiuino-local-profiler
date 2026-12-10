import { describe, it, expect, beforeAll } from 'vitest';

// #2382: the library-bean facts behind the bean comparison. The shot figures
// and the verdict now come from the server; this module keeps roast age, price
// per shot, grams left and the shared aromas, read with the bean sheet's
// helpers.
type StatsModule = typeof import('../public-src/views/library/bean-compare-stats.js');
let stats: StatsModule;

type Bean = Parameters<StatsModule['beanFacts']>[0];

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
      calcShotScore: (shot: { score?: number | null }) => shot.score ?? null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  stats = await import('../public-src/views/library/bean-compare-stats.js');
});

function bean(id: number, over: Record<string, unknown> = {}): Bean {
  return { id, name: `Bean ${id}`, bags: [], ...over };
}

// Local-date roast date `days` days before today, as the date input writes it.
function roastedDaysAgo(days: number): string {
  const d = new Date();
  d.setDate(d.getDate() - days);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

describe('bean comparison facts (#2119)', () => {
  it('prices a shot from the current bag\'s price per gram and the average dose', () => {
    const priced = bean(1, { bags: [{ id: 1, stock_g: 250, price_eur: 15, consumedG: 50, remainingG: 200, current: true }] });
    expect(stats.pricePerShot(priced, 18)).toBe(1.08);
    expect(stats.pricePerShot(priced, null)).toBeNull();
    const unpriced = bean(1, { bags: [{ id: 1, stock_g: 250, consumedG: 0, remainingG: 250, current: true }] });
    expect(stats.pricePerShot(unpriced, 18)).toBeNull();
  });

  it('reads price, grams left and roast age from the library bean', () => {
    const priced = bean(1, {
      remainingG: 199.6,
      bags: [{ id: 1, stock_g: 250, price_eur: 15, consumedG: 50, remainingG: 199.6, roastDate: roastedDaysAgo(10), current: true }],
    });
    expect(stats.beanFacts(priced, 18)).toEqual({
      pricePerShot: 1.08,
      gramsLeft: 200,
      roastAgeDays: 10,
      freshness: 'peak',
    });

    const bare = bean(2);
    expect(stats.beanFacts(bare, 18)).toEqual({
      pricePerShot: null, gramsLeft: null, roastAgeDays: null, freshness: null,
    });
  });

  it('finds the aromas both beans share across languages and spellings', () => {
    const shared = stats.sharedAromaKeys(['Blueberry', 'Chocolate', 'Zzyzx'], ['Blaubeere', 'Jasmine', ' zzyzx ']);
    expect(shared.size).toBe(2);
    expect(stats.aromaKey('Blaubeere')).toBe(stats.aromaKey('Blueberry'));
    expect(shared.has(stats.aromaKey('Blueberry'))).toBe(true);
    expect(shared.has(stats.aromaKey('Zzyzx'))).toBe(true);
    expect(stats.sharedAromaKeys(['Chocolate'], []).size).toBe(0);
    expect(stats.sharedAromaKeys(undefined, ['Chocolate']).size).toBe(0);
  });

  it('marks the better side, and nothing on a tie or a missing value', () => {
    expect(stats.betterSide(90, 80, 'higher')).toBe('a');
    expect(stats.betterSide(90, 80, 'lower')).toBe('b');
    expect(stats.betterSide(5, 5, 'higher')).toBeNull();
    expect(stats.betterSide(null, 3, 'lower')).toBeNull();
    expect(stats.betterSide(stats.freshnessRank('peak'), stats.freshnessRank('old'), 'lower')).toBe('a');
    expect(stats.betterSide(stats.freshnessRank('fading'), stats.freshnessRank('almost'), 'lower')).toBeNull();
    expect(stats.freshnessRank(null)).toBeNull();
  });
});
