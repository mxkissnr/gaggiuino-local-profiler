// #1954 slice 5: the Shot logging defaults card's Grinder field is a dropdown
// over the library, and it drives the library's single default-grinder flag
// instead of storing a name. These tests pin both halves: changing the setting
// changes what a new shot uses, and a name saved before the flag existed is
// never lost silently. Since #2379 the server turns such a name into the flag
// (Go library.LinkGrinderNames), so this card only displays it.
//
// Same fake-DOM + module-mock convention as test/write-failures-surface.test.ts;
// only the two API calls are replaced, so the real _applyShotDefaults() runs.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import type { CoffeeLibrary } from '../public-src/state/index.js';

// The tests watch toasts on their window stub.
vi.mock('../public-src/components/toast.js', () => ({
  showToast: (...args: unknown[]) => { (globalThis as unknown as { window?: { showToast?: (...a: unknown[]) => void } }).window?.showToast?.(...args); },
}));

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis so the minimal fakes need not satisfy the full
// Storage/Navigator/Window shapes.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

interface FakeEl {
  textContent: string;
  innerHTML: string;
  value: string;
  style: Record<string, string>;
  selectedOptions?: { dataset: Record<string, string> }[];
}
function makeEl(init: Partial<FakeEl> = {}): FakeEl {
  return { textContent: '', innerHTML: '', value: '', style: {}, ...init };
}

const docEls = new Map<string, FakeEl>();
g.document = { getElementById: (id: string) => docEls.get(id) };

const showToast = vi.fn();
g.window = { showToast };

const mocks = vi.hoisted(() => ({
  saveShotDefaults: vi.fn(),
  saveGrinder: vi.fn(),
}));

vi.mock('../public-src/api/shots.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/shots.js')>()),
  saveShotDefaults: mocks.saveShotDefaults,
}));

vi.mock('../public-src/api/library.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/library.js')>()),
  saveGrinder: mocks.saveGrinder,
}));

const { S } = await import('../public-src/state/index.js');
const { renderShotDefaultsSettingsCard, saveShotDefaultsSettings } =
  await import('../public-src/components/shot-defaults-settings.js');
const { _applyShotDefaults } = await import('../public-src/views/shots/annotation.js');

// A save runs behind two API calls and a re-render, so its writes are only
// observable after the microtask queue has drained.
async function flush(): Promise<void> {
  for (let i = 0; i < 20; i++) await Promise.resolve();
}

function library(grinders: { id: number; name: string; isDefault?: boolean }[]): CoffeeLibrary {
  return { beans: [{ id: 1, name: 'Bean A' }], grinders };
}

function savedDefaults(grinder = ''): Record<string, unknown> {
  return { drinkType: 'espresso', coffee: 'Bean A', beanId: 1, basketId: 3, puckScreenId: 5, grinder, dose: 18.5 };
}

function grinderSelect(): FakeEl {
  const el = docEls.get('sdGrinder');
  if (!el) throw new Error('missing #sdGrinder');
  return el;
}

// S.coffeeLibrary.grinders is typed as loose rows; the assertions below read
// the same three fields this component writes.
type GrinderRow = { id: number; name: string; isDefault?: boolean };
function grinderRows(): GrinderRow[] {
  return S.coffeeLibrary.grinders as unknown as GrinderRow[];
}

beforeEach(() => {
  vi.useFakeTimers();
  docEls.clear();
  for (const id of ['sdDrinkType', 'sdCoffee', 'sdBasket', 'sdPuckScreen', 'sdGrinder', 'sdDose']) {
    docEls.set(id, makeEl({ selectedOptions: [] }));
  }
  docEls.set('shotDefaultsSaveBtn', makeEl());

  showToast.mockReset();
  mocks.saveShotDefaults.mockReset();
  mocks.saveGrinder.mockReset();
  // Echo the body, as the server does for a successful POST.
  mocks.saveShotDefaults.mockImplementation((body: unknown) => Promise.resolve(body));
  mocks.saveGrinder.mockImplementation((id: number, payload: { isDefault?: boolean }) =>
    Promise.resolve({ id, name: `grinder ${id}`, isDefault: payload.isDefault }));

  S.coffeeLibrary = library([{ id: 1, name: 'Old' }, { id: 2, name: 'New' }]);
  S.shotDefaults = savedDefaults();
});

afterEach(() => { vi.useRealTimers(); });

describe('default grinder in shot defaults (#1954)', () => {
  it('changing the setting changes the new shot and the bean suggestion', async () => {
    expect(_applyShotDefaults({})?.grinder).toBe('');

    grinderSelect().value = '2';
    await saveShotDefaultsSettings();
    await flush();

    expect(mocks.saveGrinder).toHaveBeenCalledWith(2, { isDefault: true });
    expect(mocks.saveShotDefaults).toHaveBeenCalledWith(expect.objectContaining({ grinder: '' }));
    expect(_applyShotDefaults({})?.grinder).toBe('New');

    mocks.saveGrinder.mockClear();
    grinderSelect().value = '';
    await saveShotDefaultsSettings();
    await flush();

    expect(mocks.saveGrinder).toHaveBeenCalledWith(2, { isDefault: false });
    expect(_applyShotDefaults({})?.grinder).toBe('');
  });

  it('switching from one default to another leaves only the new row flagged', async () => {
    S.coffeeLibrary = library([{ id: 1, name: 'Old', isDefault: true }, { id: 2, name: 'New' }]);
    grinderSelect().value = '2';

    await saveShotDefaultsSettings();

    expect(grinderRows().find(r => r.id === 1)?.isDefault).toBeUndefined();
    expect(grinderRows().find(r => r.id === 2)?.isDefault).toBe(true);
  });

  it('saving with the current default still selected sends no grinder write', async () => {
    S.coffeeLibrary = library([{ id: 1, name: 'Old' }, { id: 2, name: 'New', isDefault: true }]);
    grinderSelect().value = '2';

    await saveShotDefaultsSettings();

    expect(mocks.saveGrinder).not.toHaveBeenCalled();
    expect(mocks.saveShotDefaults).toHaveBeenCalledTimes(1);
  });

  it('a failed grinder write shows the toast, sends no POST and leaves the flags', async () => {
    mocks.saveGrinder.mockResolvedValue(null);
    grinderSelect().value = '2';

    await saveShotDefaultsSettings();

    expect(showToast).toHaveBeenCalledWith('Error saving');
    expect(mocks.saveShotDefaults).not.toHaveBeenCalled();
    expect(grinderRows().find(r => r.id === 2)?.isDefault).toBeUndefined();
    expect(docEls.get('shotDefaultsSaveBtn')?.innerHTML).not.toContain('Saved');
  });

  // #1614 (the invariant test/write-failures-surface.test.ts pins): a rejected
  // shot-defaults POST must still surface the toast and show no saved label,
  // now that a flag write runs first in the same save.
  it('a rejected shot-defaults POST still shows the toast and keeps the old set', async () => {
    mocks.saveShotDefaults.mockResolvedValue(null);
    S.shotDefaults = { ...savedDefaults(), dose: 17 };

    await saveShotDefaultsSettings();

    expect(showToast).toHaveBeenCalledWith('Error saving');
    expect(docEls.get('shotDefaultsSaveBtn')?.innerHTML).not.toContain('Saved');
    // The previous defaults survive a rejected POST unchanged.
    expect(S.shotDefaults?.dose).toBe(17);
    expect(S.shotDefaults?.drinkType).toBe('espresso');
  });

  it('renders none first, ids as values and the flagged grinder selected', () => {
    S.coffeeLibrary = library([{ id: 1, name: 'Old', isDefault: true }, { id: 2, name: 'New' }]);
    S.shotDefaults = savedDefaults('New');

    renderShotDefaultsSettingsCard();

    const markup = grinderSelect().innerHTML;
    expect(markup.startsWith('<option value="">')).toBe(true);
    expect(markup).toContain('<option value="1" selected>Old</option>');
    expect(markup).toContain('<option value="2">New</option>');
  });

  it('keeps an unmatched saved name as a selected legacy option', async () => {
    S.shotDefaults = savedDefaults('K6');

    renderShotDefaultsSettingsCard();
    await flush();

    expect(grinderSelect().innerHTML).toContain('<option value="legacy" selected>K6</option>');
    expect(mocks.saveGrinder).not.toHaveBeenCalled();
    expect(mocks.saveShotDefaults).not.toHaveBeenCalled();
    expect(_applyShotDefaults({})?.grinder).toBe('K6');

    grinderSelect().value = 'legacy';
    await saveShotDefaultsSettings();

    expect(mocks.saveShotDefaults).toHaveBeenCalledWith(expect.objectContaining({ grinder: 'K6' }));
  });

  // #2379: the server turns an old saved name into the flag (Go
  // LinkGrinderNames); the card matches no names and writes nothing on render.
  it('shows a saved name a library grinder carries as the legacy option and writes nothing', async () => {
    S.shotDefaults = savedDefaults('  oLd  ');

    renderShotDefaultsSettingsCard();
    await flush();

    expect(grinderSelect().innerHTML).toContain('<option value="legacy" selected>oLd</option>');
    expect(grinderSelect().innerHTML).toContain('<option value="1">Old</option>');
    expect(mocks.saveGrinder).not.toHaveBeenCalled();
    expect(mocks.saveShotDefaults).not.toHaveBeenCalled();
    expect(grinderRows().find(r => r.id === 1)?.isDefault).toBeUndefined();
  });
});

// #1960: the Coffee field had the same gap the grinder field got a carve-out
// for in #1954 — a saved bean that left the library had no option, so saving
// the card silently dropped it.
function coffeeSelect(): FakeEl {
  const el = docEls.get('sdCoffee');
  if (!el) throw new Error('missing #sdCoffee');
  return el;
}

describe('a saved default bean outside the library (#1960)', () => {
  it('renders it once as a selected option and keeps it through a save', async () => {
    S.shotDefaults = { ...savedDefaults(), coffee: 'Gone Bean', beanId: 7 };

    renderShotDefaultsSettingsCard();

    const markup = coffeeSelect().innerHTML;
    expect(markup.match(/Gone Bean/g)).toHaveLength(2); // the value and the label of one option
    expect(markup).toContain('<option value="Gone Bean" data-bean-id="7" selected>Gone Bean</option>');

    coffeeSelect().value = 'Gone Bean';
    coffeeSelect().selectedOptions = [{ dataset: { beanId: '7' } }];
    await saveShotDefaultsSettings();

    expect(mocks.saveShotDefaults).toHaveBeenCalledWith(
      expect.objectContaining({ coffee: 'Gone Bean', beanId: 7 }),
    );
  });

  it('adds no extra option for a saved bean that is in the library', () => {
    renderShotDefaultsSettingsCard();

    const markup = coffeeSelect().innerHTML;
    expect(markup.match(/Bean A/g)).toHaveLength(2); // value and label of the library option
    expect(markup).toContain('<option value="Bean A" data-bean-id="1" selected>Bean A</option>');
  });
});
