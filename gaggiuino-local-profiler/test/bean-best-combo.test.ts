// #2329: the bean card shows the best combo the server picked. The card renders
// an empty slot and fillBestCombo fills it after the sheet is in the DOM.
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';

vi.mock('../public-src/api/library.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/library.js')>()),
  getGrindSuggestion: vi.fn(),
}));

type BeanCardModule = typeof import('../public-src/views/library/bean-card.js');

let fillBestCombo: BeanCardModule['fillBestCombo'];
let getGrindSuggestion: ReturnType<typeof vi.fn>;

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
  ({ fillBestCombo } = await import('../public-src/views/library/bean-card.js'));
  ({ getGrindSuggestion } = await import('../public-src/api/library.js') as unknown as { getGrindSuggestion: ReturnType<typeof vi.fn> });
});

beforeEach(() => {
  getGrindSuggestion.mockReset();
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
