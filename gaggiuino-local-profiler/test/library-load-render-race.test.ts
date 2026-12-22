import { describe, it, expect, beforeEach } from 'vitest';

// library.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/sidebar-month-toggle.test.ts and
// test/library-profile-editor.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
interface LibraryModule {
  loadLibrary: () => Promise<void>;
  renderBeanCard: (b: unknown, beans: unknown[]) => string;
}
const { loadLibrary, renderBeanCard } = (await import('../public-src/views/library.js')) as unknown as LibraryModule;

// #526: loadLibrary()'s fetch is fired unawaited from main.ts's init
// sequence and races switchMode('library') (mode.ts), which renders the
// bean list straight off S.coffeeLibrary the moment the view opens. If that
// happens before this fetch resolves, the render sees the still-empty
// default and — before this fix — nothing re-rendered it afterwards, so a
// bean's flavor-wheel button (data-action="open-flavor-wheel") stayed
// invisible for the rest of the session even once the data had arrived.
// Stub only the DOM the load path touches, same "fake minimal document"
// approach the other frontend tests use instead of pulling in jsdom.
interface FakeDocument {
  beanListUI: { innerHTML: string };
  document: {
    getElementById: (id: string) => { innerHTML: string } | undefined;
    querySelectorAll: () => never[];
  };
}

function fakeDocument(): FakeDocument {
  const beanListUI = { innerHTML: '' };
  const elements: Record<string, { innerHTML: string }> = {
    beanListUI,
    grinderListUI: { innerHTML: '' },
  };
  return {
    beanListUI,
    document: {
      getElementById: (id: string) => elements[id],
      querySelectorAll: () => [],
    },
  };
}

const bean = {
  id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun',
  origin: 'ET', variety: 'Heirloom', process: 'Washed', roastType: 'filter',
  flavors: ['Jasmin', 'Zitrone', 'Bergamotte', 'Schwarzer Tee'],
  bags: [{ id: 1, stock_g: 250, consumedG: 100, remainingG: 150, current: true }],
};

describe('loadLibrary (#526 render race)', () => {
  beforeEach(() => {
    S.coffeeLibrary = { beans: [], grinders: [] };
    S.shots = [];
  });

  it('renders the flavor-wheel button once the fetch resolves, even though the bean list was already on screen (empty) beforehand', async () => {
    const { beanListUI, document } = fakeDocument();
    g.document = document;
    // Simulates switchMode('library') having already rendered the
    // still-empty default list before this fetch resolves.
    beanListUI.innerHTML = '<div class="lib-empty">no beans yet</div>';

    g.fetch = () => Promise.resolve({ ok: true, json: () => Promise.resolve({ beans: [bean], grinders: [] }) });
    await loadLibrary();
    // One-shelf layout (#1330): the bean renders as a tile that opens the
    // detail sheet, where the flavor-wheel action now lives. A rendered tile
    // proves the fetch re-rendered the list (#526); the card is rendered
    // directly to pin that the action is still reachable.
    expect(beanListUI.innerHTML).toContain('data-action="open-bean-sheet"');
    expect(renderBeanCard(S.coffeeLibrary.beans[0], S.coffeeLibrary.beans)).toContain('data-action="open-flavor-wheel"');
  });

  it('is a harmless no-op re-render when the Library view is not the current DOM (elements absent)', async () => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    g.fetch = () => Promise.resolve({ ok: true, json: () => Promise.resolve({ beans: [bean], grinders: [] }) });
    await expect(loadLibrary()).resolves.toBeUndefined();
    expect(S.coffeeLibrary.beans).toEqual([bean]);
  });
});

// The server resolves the shot defaults against the library, so a renamed or
// deleted bean must reach new shots without a page reload.
it('reads the shot defaults again when the library changed', async () => {
  g.document = fakeDocument().document;
  S.shotDefaults = { coffee: 'Old name', beanId: 1 };
  S.coffeeLibrary = { beans: [bean], grinders: [] };
  g.fetch = (url: string) => Promise.resolve({ ok: true, json: () => Promise.resolve(
    String(url).includes('shots/defaults') ? { coffee: 'New name', beanId: 1 } : { beans: [{ ...bean, name: 'New name' }], grinders: [] }) });
  await loadLibrary();
  expect(S.shotDefaults).toEqual({ coffee: 'New name', beanId: 1 });
});
