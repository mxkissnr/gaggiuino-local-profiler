// #2329: the bean card shows the best combo the server picked. The card renders
// an empty slot and fillBestCombo fills it after the sheet is in the DOM.
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';

vi.mock('../public-src/api/library.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/library.js')>()),
  getGrindSuggestion: vi.fn(),
}));

vi.mock('../public-src/api/analytics.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/analytics.js')>()),
  getBeanRating: vi.fn(),
}));

type BeanCardModule = typeof import('../public-src/views/library/bean-card.js');

let fillBestCombo: BeanCardModule['fillBestCombo'];
let fillBeanRating: BeanCardModule['fillBeanRating'];
let getGrindSuggestion: ReturnType<typeof vi.fn>;
let getBeanRating: ReturnType<typeof vi.fn>;
let S: (typeof import('../public-src/state/index.js'))['S'];

// bean-card pulls in state/index.ts and i18n.ts, which read localStorage and
// navigator at module load — stub the minimum, same approach as the
// dial-in wizard scale test.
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
  ({ fillBestCombo, fillBeanRating } = await import('../public-src/views/library/bean-card.js'));
  ({ getGrindSuggestion } = await import('../public-src/api/library.js') as unknown as { getGrindSuggestion: ReturnType<typeof vi.fn> });
  ({ getBeanRating } = await import('../public-src/api/analytics.js') as unknown as { getBeanRating: ReturnType<typeof vi.fn> });
  ({ S } = await import('../public-src/state/index.js'));
});

beforeEach(() => {
  getGrindSuggestion.mockReset();
  getBeanRating.mockReset();
});

interface FakeSlot {
  innerHTML: string;
}

function rootWithSlot(beanId: number): { root: ParentNode; slot: FakeSlot } {
  const slot: FakeSlot = { innerHTML: '' };
  const root = {
    querySelector: (selector: string) => (selector === `[data-best-combo-bean="${beanId}"]` ? slot : null),
  } as unknown as ParentNode;
  return { root, slot };
}

function suggestion(combos: { grinder: string; grindSetting: string; avgScore: number; shotCount: number }[]) {
  return {
    combos,
    prefill: null,
    recent: null,
    startGrind: null,
  };
}

describe('bean card best combo (#2329)', () => {
  it('fills the slot with the served best combo', async () => {
    getGrindSuggestion.mockResolvedValue(suggestion([
      { grinder: 'Niche', grindSetting: '18', avgScore: 85, shotCount: 4 },
    ]));
    const { root, slot } = rootWithSlot(7);
    await fillBestCombo(root, { id: 7, name: 'Bean A' });
    expect(String(slot.innerHTML)).toContain('Niche');
    expect(String(slot.innerHTML)).toContain('lib-best-combo-row');
    expect(getGrindSuggestion).toHaveBeenCalledWith({ beanId: 7, bean: 'Bean A' });
  });

  it('leaves the slot empty without a combo or on a failed request', async () => {
    getGrindSuggestion.mockResolvedValue({ combos: [], prefill: null, recent: null, startGrind: null });
    const empty = rootWithSlot(7);
    await fillBestCombo(empty.root, { id: 7, name: 'Bean A' });
    expect(empty.slot.innerHTML).toBe('');

    getGrindSuggestion.mockRejectedValue(new Error('offline'));
    const failed = rootWithSlot(7);
    await fillBestCombo(failed.root, { id: 7, name: 'Bean A' });
    expect(failed.slot.innerHTML).toBe('');
  });

  it('asks the server only when the card carries a slot', async () => {
    const root = { querySelector: () => null } as unknown as ParentNode;
    await fillBestCombo(root, { id: 7, name: 'Bean A' });
    expect(getGrindSuggestion).not.toHaveBeenCalled();
  });
});

function rootWithRatingSlot(beanId: number): { root: ParentNode; slot: FakeSlot } {
  const slot: FakeSlot = { innerHTML: '' };
  const root = {
    querySelector: (selector: string) => (selector === `[data-bean-rating="${beanId}"]` ? slot : null),
  } as unknown as ParentNode;
  return { root, slot };
}

describe('bean card rating (#2389)', () => {
  it('fills the slot with the served rating of the active machine', async () => {
    S.currentLang = 'en';
    S.activeMachineId = 2;
    getBeanRating.mockResolvedValue({ rating: 4.3, ratedShots: 3 });
    const { root, slot } = rootWithRatingSlot(7);
    await fillBeanRating(root, { id: 7 });
    expect(getBeanRating).toHaveBeenCalledWith({ bean: 7, machine: 2 });
    const out = String(slot.innerHTML);
    expect(out).toContain('lib-rating-num">4.3<');
    expect(out.split('lib-star on').length - 1).toBe(4);
    expect(out).toContain('Avg of 3 shots');
  });

  it('asks for every machine when all machines or none are active', async () => {
    getBeanRating.mockResolvedValue({ rating: 5, ratedShots: 1 });
    S.activeMachineId = 'all';
    await fillBeanRating(rootWithRatingSlot(7).root, { id: 7 });
    S.activeMachineId = null;
    await fillBeanRating(rootWithRatingSlot(7).root, { id: 7 });
    expect(getBeanRating).toHaveBeenNthCalledWith(1, { bean: 7, machine: null });
    expect(getBeanRating).toHaveBeenNthCalledWith(2, { bean: 7, machine: null });
  });

  it('leaves the slot empty for an unrated bean or a failed request', async () => {
    getBeanRating.mockResolvedValue({ rating: null, ratedShots: 0 });
    const unrated = rootWithRatingSlot(7);
    await fillBeanRating(unrated.root, { id: 7 });
    expect(unrated.slot.innerHTML).toBe('');

    getBeanRating.mockRejectedValue(new Error('offline'));
    const failed = rootWithRatingSlot(7);
    await fillBeanRating(failed.root, { id: 7 });
    expect(failed.slot.innerHTML).toBe('');
  });

  it('asks the server for the rating only when the card carries a slot', async () => {
    const root = { querySelector: () => null } as unknown as ParentNode;
    await fillBeanRating(root, { id: 7 });
    expect(getBeanRating).not.toHaveBeenCalled();
  });
});
