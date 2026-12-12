import { describe, it, expect, beforeAll, vi } from 'vitest';
import type { AnalyticsReport } from '../public-src/api/analytics.js';

// The shelf renders the Go report's bean rows (#2320), so the rendering tests
// hand the analytics shared module a report through this stub.
const reportStub = vi.hoisted(() => ({ beans: [] as AnalyticsReport['beans'] }));
vi.mock('../public-src/api/analytics.js', () => ({
  getAnalytics: vi.fn(() => Promise.resolve({
    summary: { shots: 0, avgScore: null, delta: null, trendWarning: null },
    trend: { long: false, avg: null, points: [], days: [] },
    recipe: { dose: null, yield: null, ratio: null, ratioShots: 0, time: null, grindMin: null, grindMax: null },
    beans: reportStub.beans,
    dialin: [],
    profiles: [],
    grinders: [],
    baskets: [],
    puckScreens: [],
    machines: [],
    doseBins: [],
    ratioBins: [],
    hours: [],
    heatmap: [],
    calendar: {
      today: '2026-05-20',
      days: [],
      stats: { current: 0, longest: null, busiest: null, perfect: 0, perfectShare: 0 },
    },
    facts: [],
    worldMap: { countries: [], points: [] },
  } satisfies AnalyticsReport)),
}));

// The shelf loads its photos itself, straight from bean-image.ts — never through
// views/library.ts (whose namespace isn't initialised yet when analytics
// renders). Mock the loader so the behavioural test below can assert it is what
// fills the shelf tiles.
const imageMocks = vi.hoisted(() => ({ loadBeanImageBlobUrl: vi.fn(() => Promise.resolve('blob:fake')) }));
vi.mock('../public-src/bean-image.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/bean-image.js')>()),
  loadBeanImageBlobUrl: imageMocks.loadBeanImageBlobUrl,
}));

async function flushPromises(times = 10): Promise<void> {
  for (let i = 0; i < times; i += 1) await Promise.resolve();
}

// Same harness as analytics-new-charts.test.ts: analytics.ts pulls in
// state/index.ts/i18n.ts (localStorage/navigator at module load) and calls
// window.calcShotScore at runtime, so stub a minimal scoring window.
type Analytics = typeof import('../public-src/views/analytics.js');
let _sortBeanShelfRows: Analytics['_sortBeanShelfRows'];

type ShelfRow = AnalyticsReport['beans'][number];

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
      calcShotScore: (shot: { score?: number | undefined }) => shot.score ?? null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  ({ _sortBeanShelfRows } = await import('../public-src/views/analytics.js'));
});

const row = (o: Partial<ShelfRow> & { name: string }): ShelfRow => ({
  key: o.key ?? `name:${o.name.toLowerCase()}`,
  name: o.name,
  beanId: o.beanId ?? null,
  shots: o.shots ?? 1,
  avgScore: o.avgScore ?? null,
  best: o.best ?? null,
  hundreds: o.hundreds ?? 0,
  avgTime: o.avgTime ?? null,
  firstGood: o.firstGood ?? null,
  lastGrind: o.lastGrind ?? null,
  trend: o.trend ?? null,
});

describe('bean shelf sort chips (#2093)', () => {
  it('marks the chosen sort through aria-pressed and never toggles a class', async () => {
    const chip = (sort: 'score' | 'shots') => ({
      dataset: { sort },
      attrs: {} as Record<string, string>,
      setAttribute(name: string, value: string): void { this.attrs[name] = value; },
      classList: {
        toggle: (): void => { throw new Error('a sort chip must not toggle a class'); },
        add: (): void => { throw new Error('a sort chip must not toggle a class'); },
        remove: (): void => { throw new Error('a sort chip must not toggle a class'); },
      },
    });
    const score = chip('score');
    const shots = chip('shots');
    const beanShelf = { innerHTML: '' };
    const count = { textContent: '' };
    const chipQuery = '[data-action="set-bean-shelf-sort"]';
    vi.resetModules();

    // Leave document undefined during the import (views/library/bags.ts wires a
    // document-level pointerdown handler at load time), then hand the shelf a
    // minimal stand-in for the render that setBeanShelfSort triggers.
    Object.defineProperty(globalThis, 'document', { value: undefined, configurable: true, writable: true });
    Object.defineProperty(globalThis, 'window', {
      value: { calcShotScore: (s: { score?: number }) => s.score ?? null, getShotData: () => ({}) },
      configurable: true, writable: true,
    });
    const { S } = await import('../public-src/state/index.js');
    const { setBeanShelfSort } = await import('../public-src/views/analytics.js');
    const { loadAnalyticsReport } = await import('../public-src/views/analytics/shared.js');
    S.shots = [];
    S.coffeeLibrary = { beans: [{ id: 7, name: 'Bean A' }], grinders: [], recipes: [], milks: [], baskets: [], puckScreens: [] };
    reportStub.beans = [row({ name: 'Bean A', beanId: 7, shots: 3 })];
    await loadAnalyticsReport();

    Object.defineProperty(globalThis, 'document', {
      value: {
        getElementById: (id: string) => (id === 'beanShelf' ? beanShelf : id === 'beanShelfCount' ? count : null),
        querySelectorAll: (selector: string) => (selector === chipQuery ? [score, shots] : []),
        querySelector: (): null => null,
        addEventListener: (): void => {},
        removeEventListener: (): void => {},
        documentElement: { lang: 'en' },
      },
      configurable: true, writable: true,
    });

    setBeanShelfSort('shots');
    expect(shots.attrs['aria-pressed']).toBe('true');
    expect(score.attrs['aria-pressed']).toBe('false');

    setBeanShelfSort('score');
    expect(score.attrs['aria-pressed']).toBe('true');
    expect(shots.attrs['aria-pressed']).toBe('false');

    // Each switch redraws from the mocked report, not from page shots.
    expect(beanShelf.innerHTML).toContain('analytics-shelf-tile');
    expect(count.textContent).toContain('1 bean');
  });
});

describe('bean shelf renders its own thumbnails (#1467)', () => {
  it('loads each shelf photo through bean-image without importing views/library', async () => {
    // Regression: analytics.ts imported the loader from ./library.js, which is
    // not initialised yet when statistics render, so the console threw "Cannot
    // read properties of undefined (reading 'loadBeanThumbnails')". A fresh
    // module graph with no library import must still render the shelf and fill
    // its tiles from bean-image.
    vi.resetModules();
    imageMocks.loadBeanImageBlobUrl.mockClear();
    imageMocks.loadBeanImageBlobUrl.mockResolvedValue('blob:fake');

    const img = { dataset: { beanId: '7' }, src: '' };
    const beanShelf = { innerHTML: '' };
    const count = { textContent: '' };
    Object.defineProperty(globalThis, 'window', {
      value: { calcShotScore: (s: { score?: number }) => s.score ?? null, getShotData: () => ({}) },
      configurable: true, writable: true,
    });

    const { S } = await import('../public-src/state/index.js');
    S.shots = [];
    S.coffeeLibrary = {
      beans: [{ id: 7, name: 'Bean A', image: 'photo.jpg' }],
      grinders: [],
      recipes: [], milks: [], baskets: [], puckScreens: [],
    };
    reportStub.beans = [row({ name: 'Bean A', beanId: 7, shots: 1, avgScore: 88 })];

    const { buildBeanShelf } = await import('../public-src/views/analytics.js');
    const { loadAnalyticsReport } = await import('../public-src/views/analytics/shared.js');
    await loadAnalyticsReport();

    // Installed only after the import chain has run: views/library/bags.ts wires a
    // document-level pointerdown handler behind a `typeof document !== 'undefined'`
    // guard at import time, so leave document undefined during import (as the
    // sibling harness does) and provide it for the render itself.
    Object.defineProperty(globalThis, 'document', {
      value: {
        getElementById: (id: string) => (id === 'beanShelf' ? beanShelf : id === 'beanShelfCount' ? count : null),
        querySelectorAll: (selector: string) => (selector.includes('.lib-shelf-img') ? [img] : []),
        querySelector: (): null => null,
        addEventListener: (): void => {},
        removeEventListener: (): void => {},
        documentElement: { lang: 'en' },
      },
      configurable: true, writable: true,
    });

    expect(() => buildBeanShelf()).not.toThrow();
    await flushPromises();

    expect(imageMocks.loadBeanImageBlobUrl).toHaveBeenCalledWith(7);
    expect(img.src).toBe('blob:fake');
    expect(beanShelf.innerHTML).toContain('analytics-shelf-tile');
  });
});

// #1625: a shot counts for the bean whose beanId it carries, even after the
// bean was renamed and the shot's free-text name went stale. Grouping the shots
// into one row is the Go report's job (#2320's BeanGroup, pinned by
// service_test.go's TestSamplesGroupBeansByLibraryID and
// mcp/tools_read_test.go's TestAnalyticsBeanGroupFollowsLibraryID); what the
// browser still owns is joining a served row back to its library bean, and that
// is the join this file's tiles expose.
async function renderShelf(
  rows: readonly ShelfRow[],
  beans: readonly { id: number; name: string; image?: string }[],
): Promise<{ html: string; count: string }> {
  vi.resetModules();
  const beanShelf = { innerHTML: '' };
  const count = { textContent: '' };
  // Leave document undefined during the import: views/library/bags.ts wires a
  // document-level handler at load time. The render gets a stand-in below.
  Object.defineProperty(globalThis, 'document', { value: undefined, configurable: true, writable: true });
  Object.defineProperty(globalThis, 'window', {
    value: { calcShotScore: (s: { score?: number }) => s.score ?? null, getShotData: () => ({}) },
    configurable: true, writable: true,
  });

  const { S } = await import('../public-src/state/index.js');
  const { buildBeanShelf } = await import('../public-src/views/analytics.js');
  const { loadAnalyticsReport } = await import('../public-src/views/analytics/shared.js');
  S.shots = [];
  S.coffeeLibrary = { beans: [...beans], grinders: [], recipes: [], milks: [], baskets: [], puckScreens: [] };
  reportStub.beans = [...rows];
  await loadAnalyticsReport();

  Object.defineProperty(globalThis, 'document', {
    value: {
      getElementById: (id: string) => (id === 'beanShelf' ? beanShelf : id === 'beanShelfCount' ? count : null),
      querySelectorAll: (): [] => [],
      querySelector: (): null => null,
      addEventListener: (): void => {},
      removeEventListener: (): void => {},
      documentElement: { lang: 'en' },
    },
    configurable: true, writable: true,
  });

  buildBeanShelf();
  return { html: beanShelf.innerHTML, count: count.textContent };
}

describe('bean shelf renders the served rows (#2320)', () => {
  it('keeps the report order instead of ranking the rows again', async () => {
    // Tied averages served in an order that is NOT by score: the Go report
    // already ranked them, so the shelf must keep "B" ahead of "A" as given.
    const { html } = await renderShelf(
      [row({ name: 'B', shots: 4, avgScore: 90 }), row({ name: 'A', shots: 4, avgScore: 90 })],
      [],
    );
    const b = html.indexOf('data-name="B"');
    const a = html.indexOf('data-name="A"');
    expect(b).toBeGreaterThan(-1);
    expect(a).toBeGreaterThan(b);
    // Every served row gets a tile: no client-side grouping or dropping.
    expect(html.match(/analytics-shelf-tile/g) ?? []).toHaveLength(2);
  });

  it('joins a renamed row to its library bean by beanId, not by its stale name', async () => {
    const { html } = await renderShelf(
      [row({ name: 'Old Name', beanId: 1, shots: 2 })],
      [{ id: 1, name: 'Current Name', image: 'photo.jpg' }],
    );
    // The library bean has a photo, so the tile draws it and names bean 1.
    expect(html).toContain('lib-shelf-img');
    expect(html).toContain('data-bean-id="1"');
  });

  it('prefers the beanId over a name that matches a different bean', async () => {
    const { html } = await renderShelf(
      [row({ name: 'Shared Name', beanId: 4 })],
      [{ id: 3, name: 'Shared Name', image: 'a.jpg' }, { id: 4, name: 'Other', image: 'b.jpg' }],
    );
    expect(html).toContain('data-bean-id="4"');
    expect(html).not.toContain('data-bean-id="3"');
  });

  it('falls back to a case-insensitive name when the row has no beanId', async () => {
    const { html } = await renderShelf(
      [row({ name: 'ethiopia guji', beanId: null })],
      [{ id: 2, name: 'Ethiopia Guji', image: 'photo.jpg' }],
    );
    expect(html).toContain('data-bean-id="2"');
  });

  it('leaves a dangling beanId with no matching name unmatched', async () => {
    const { html } = await renderShelf(
      [row({ name: 'Gone Bean', beanId: 99 })],
      [{ id: 5, name: 'Known', image: 'photo.jpg' }],
    );
    expect(html).not.toContain('lib-shelf-img');
    // No photo means the placeholder, seeded with the row's own initials.
    expect(html).toContain('lib-shelf-ph');
    expect(html).toContain('GB');
  });
});

describe('bean shelf empty text names the period (#2424)', () => {
  it('names the period when the period has no bean rows (#2424)', async () => {
    // The report only carries the period's beans, so an empty shelf means "no
    // shots with a bean in this period", not "no beans anywhere yet". The
    // default filter (localStorage empty) is 30 days.
    const { html } = await renderShelf([], []);
    expect(html).toContain('No shots with a bean in the last 30 days.');
    expect(html).not.toContain('No beans entered');
  });
});

describe('_sortBeanShelfRows (#1467)', () => {
  it('sorts by shot count and keeps the server order for equal counts', () => {
    const serverOrder = [
      row({ name: 'A', shots: 2, avgScore: 88 }),
      row({ name: 'B', shots: 5, avgScore: 70 }),
      row({ name: 'C', shots: 2, avgScore: 91 }),
    ];
    const sorted = _sortBeanShelfRows(serverOrder, 'shots');
    expect(sorted.map(r => r.name)).toEqual(['B', 'A', 'C']);
    // Equal counts keep the score order the server sent (A before C), not a
    // fresh comparison of their own scores.
    expect(sorted.map(r => r.shots)).toEqual([5, 2, 2]);
    expect(sorted.map(r => r.avgScore)).toEqual([70, 88, 91]);
  });

  it('keeps the server order for the score sort', () => {
    const serverOrder = [
      row({ name: 'C', avgScore: 90 }),
      row({ name: 'A', avgScore: 90 }),
      row({ name: 'D', avgScore: 70 }),
      row({ name: 'B', avgScore: null }),
    ];
    const sorted = _sortBeanShelfRows(serverOrder, 'score');
    // No client-side ranking: the report already ranks by average score with
    // nulls last, so the shelf keeps that order even across ties.
    expect(sorted.map(r => r.name)).toEqual(serverOrder.map(r => r.name));
    expect(sorted).not.toBe(serverOrder);
  });

  it('does not mutate the input array', () => {
    const rows = [row({ name: 'A', avgScore: 50 }), row({ name: 'B', avgScore: 90 })];
    _sortBeanShelfRows(rows, 'score');
    expect(rows.map(r => r.name)).toEqual(['A', 'B']);
  });
});
