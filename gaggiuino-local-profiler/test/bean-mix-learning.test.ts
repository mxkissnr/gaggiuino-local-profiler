import { describe, it, expect, beforeAll, beforeEach } from 'vitest';
import type { ShotLike } from '../public-src/views/shots/utils.js';

// Bean mix (#1837): a mixed shot records 2-4 beans in one dose and names only
// its primary bean at the top level. It must therefore never feed per-bean
// learning — grind advice, best combos, grind baselines, last used grind,
// per-bean analytics — while overall statistics keep counting it. This file
// proves that for every place the slice touched, and that the single-bean path
// is unchanged.

type BeanMixModule = typeof import('../public-src/shared/bean-mix.js');
type ShotUtils = typeof import('../public-src/views/shots/utils.js');
type BeanCardModule = typeof import('../public-src/views/library/bean-card.js');
type BeanCardRow = Parameters<BeanCardModule['renderBeanCard']>[0];

let beanMix: BeanMixModule['beanMix'];
let isBeanMix: BeanMixModule['isBeanMix'];
let beanLabel: BeanMixModule['beanLabel'];
let findPreviousShotForBean: ShotUtils['findPreviousShotForBean'];
let isNewestShotForBean: ShotUtils['isNewestShotForBean'];
let renderBeanCard: BeanCardModule['renderBeanCard'];

// These modules pull in state/index.ts and i18n.ts, which read
// localStorage/navigator at module load — stub the minimum, same approach as
// best-grind-combo.test.ts / grind-baseline.test.ts.
beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en' },
    configurable: true, writable: true,
  });
  // The bean card scores its shots through window.calcShotScore.
  Object.defineProperty(globalThis, 'window', {
    value: {
      calcShotScore: (shot: { score?: number | null }) => shot.score ?? null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  ({ beanMix, isBeanMix, beanLabel } = await import('../public-src/shared/bean-mix.js'));
  ({ findPreviousShotForBean, isNewestShotForBean } = await import('../public-src/views/shots/utils.js'));
  ({ renderBeanCard } = await import('../public-src/views/library/bean-card.js'));
});

function at<T>(arr: readonly T[], i: number): T {
  const v = arr[i];
  if (v === undefined) throw new Error(`missing element at index ${i}`);
  return v;
}

const MIX = [
  { beanId: 1, coffee: 'Bean A', grams: 10 },
  { beanId: 2, coffee: 'Bean B', grams: 8 },
];

describe('bean-mix helper', () => {
  it('returns the parts of a real mix', () => {
    expect(beanMix({ beanMix: MIX })).toEqual([
      { beanId: 1, coffee: 'Bean A', grams: 10 },
      { beanId: 2, coffee: 'Bean B', grams: 8 },
    ]);
    expect(isBeanMix({ beanMix: MIX })).toBe(true);
  });

  it('treats a single-bean annotation as no mix at all', () => {
    expect(beanMix({ coffee: 'Bean A' })).toBeNull();
    expect(beanMix({ coffee: 'Bean A', beanMix: null })).toBeNull();
    expect(beanMix(null)).toBeNull();
    expect(isBeanMix({ coffee: 'Bean A' })).toBe(false);
    // One part is not a mix — the same 2-part minimum as Go's BeanMix.
    expect(beanMix({ beanMix: [at(MIX, 0)] })).toBeNull();
    expect(isBeanMix({ beanMix: [at(MIX, 0)] })).toBe(false);
  });

  it('drops malformed parts and needs two good ones to keep the mix', () => {
    expect(beanMix({ beanMix: [{ coffee: 'Bean C', grams: 0 }, ...MIX] })).toHaveLength(2);
    expect(beanMix({ beanMix: [at(MIX, 0), { coffee: '', grams: 4 }] })).toBeNull();
  });

  it('labels a mix as "A + B", with grams on request', () => {
    expect(beanLabel({ beanMix: MIX })).toBe('Bean A + Bean B');
    expect(beanLabel({ beanMix: MIX }, true)).toBe('Bean A 10 g + Bean B 8 g');
  });

  it('labels a single-bean shot with its coffee name', () => {
    expect(beanLabel({ coffee: 'Bean A' })).toBe('Bean A');
    expect(beanLabel({ coffee: 'Bean A' }, true)).toBe('Bean A');
  });
});

describe('grind baseline ignores mixed shots (#1837)', () => {
  const beanShot = (id: number, grindSetting: string, timestamp: number): ShotLike => ({
    id, timestamp, annotation: { coffee: 'Bean A', grindSetting },
  });
  const mixShot = (id: number, grindSetting: string, timestamp: number): ShotLike => ({
    id, timestamp, annotation: { coffee: 'Bean A', grindSetting, beanMix: MIX },
  });

  it('findPreviousShotForBean never returns a mixed shot', () => {
    const shots = [beanShot(1, '18', 100), mixShot(2, '14', 200), beanShot(3, '19', 300)];
    expect(findPreviousShotForBean(shots, at(shots, 2))?.id).toBe(1);
    // A mixed shot has no baseline of its own.
    expect(findPreviousShotForBean(shots, at(shots, 1))).toBeNull();
  });

  it('isNewestShotForBean is false for a mixed shot', () => {
    const shots = [beanShot(1, '18', 100), mixShot(2, '14', 200)];
    expect(isNewestShotForBean(shots, at(shots, 1))).toBe(false);
    // A later mixed shot does not displace the older single-bean shot either.
    expect(isNewestShotForBean(shots, at(shots, 0))).toBe(true);
  });
});

describe('per-bean views skip mixed shots, overall stats keep them (#1837)', () => {
  let S: (typeof import('../public-src/state/index.js'))['S'];

  beforeEach(async () => {
    ({ S } = await import('../public-src/state/index.js'));
    S.currentLang = 'en';
    S.coffeeLibrary = {
      beans: [
        { id: 7, name: 'Bean A', roastDate: '2024-01-01', bags: [] },
        { id: 8, name: 'Bean B', roastDate: '2024-01-01', bags: [] },
      ],
      grinders: [],
    };
  });

  it('the bean card leaves the rating to the served value, not the shot list', () => {
    S.shots = [
      { id: 1, timestamp: 1001, annotation: { beanId: 7, coffee: 'Bean A', rating: '4' } },
      { id: 2, timestamp: 1002, annotation: { beanId: 7, coffee: 'Bean A', rating: '1', beanMix: MIX } },
    ];
    const bean: BeanCardRow = { id: 7, name: 'Bean A', bags: [] };

    // #2389: the card renders a slot and the server rates the bean, so neither
    // a single-bean nor a mixed shot's rating is averaged into the markup.
    const card = renderBeanCard(bean, [bean]);
    expect(card).toContain('data-bean-rating="7"');
    expect(card).not.toContain('lib-rating-row');

    S.shots = [
      { id: 2, timestamp: 1002, annotation: { beanId: 7, coffee: 'Bean A', rating: '1', beanMix: MIX } },
    ];
    const mixOnly = renderBeanCard(bean, [bean]);
    expect(mixOnly).toContain('data-bean-rating="7"');
    expect(mixOnly).not.toContain('lib-rating-num');
  });

  it('the bean card shows the last single-bean grind, not a later mixed one', () => {
    S.shots = [
      { id: 1, timestamp: 1001, score: 90, annotation: { beanId: 7, coffee: 'Bean A', grinder: 'Niche Zero', grindSetting: '18' } },
      { id: 2, timestamp: 1002, score: 60, annotation: { beanId: 7, coffee: 'Bean A', grinder: 'Niche Zero', grindSetting: '14', beanMix: MIX } },
    ];
    const bean: BeanCardRow = {
      id: 7, name: 'Bean A', roastDate: '2024-01-01', bags: [],
    };

    const card = renderBeanCard(bean, [bean]);
    expect(card).toContain('Niche Zero @ 18');
    expect(card).not.toContain('Niche Zero @ 14');
  });
});
