import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { ShotMeta } from '../public-src/state/index.js';

// shots/index.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/library-profile-editor.test.ts and
// test/library-load-render-race.test.ts). vitest's node environment has no
// browser globals, so the fakes go through a loose view of globalThis rather
// than satisfying the full Storage/Navigator/Document shapes (the same bridge
// test/shots-load-all-meta-throttle.test.ts uses).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

// loadData() also refreshes the trash list; this fake document has no toast
// element, and the trash page below is a failing response, so the error path
// would otherwise build a toast and reject outside the test.
vi.mock('../public-src/components/toast.js', () => ({ showToast: vi.fn() }));

const { S } = await import('../public-src/state/index.js');
const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');
const { loadData } = await import('../public-src/views/shots/index.js');
const { loadErrorText } = await import('../public-src/views/shots/detail-page.js');
const { t } = await import('../public-src/i18n.js');

// The few nodes the load path writes to; it sets either innerHTML or style on
// each of them, so both stay optional.
interface FakeShotsElement {
  innerHTML?: string;
  style?: Record<string, string>;
}

// Stub only the DOM the load path touches, same "fake minimal document"
// approach the other frontend tests use instead of pulling in jsdom.
function fakeDocument() {
  const elements: Record<string, FakeShotsElement> = {
    shots:          { innerHTML: '' },
    'empty-state':  { style: {} },
    'chart-area':   { style: {} },
  };
  return {
    elements,
    document: {
      getElementById: (id: string) => elements[id],
      querySelectorAll: () => [],
    },
  };
}

const shotA: ShotMeta = { id: 1, machineId: 1, timestamp: 1000, duration: 250 };
const shotB: ShotMeta = { id: 2, machineId: 1, timestamp: 2000, duration: 250 };

// One api/shots response body. A `json: async () => …` would trip
// @typescript-eslint/require-await, hence the explicit Promise.resolve.
function shotsResponse(shots: ShotMeta[]): Response {
  return { ok: true, json: () => Promise.resolve({ shots, nextCursor: null, hasMore: false }) } as unknown as Response;
}

describe('loadData (#644 race)', () => {
  beforeEach(() => {
    fetchSpy.mockReset();
    S.allShots = [];
    S.shots = [];
    S.machineReachable = null;
    S.currentSort = 'newest';
    // Filters every shot out of S.shots regardless of which fetch resolves
    // (no machine registered with this id) — keeps the assertion focused on
    // the race guard itself rather than pulling in the full chart-rendering
    // path (updateView()), which only runs when S.shots is non-empty.
    S.activeMachineId = 999;
  });

  it('the later-fired call wins even when its response resolves before the earlier call\'s', async () => {
    const { document } = fakeDocument();
    g.document = document;

    // Assigned by the promise executors below, so TS cannot prove they are
    // set before the explicit resolve calls further down.
    let resolveA!: (value: Response) => void;
    let resolveB!: (value: Response) => void;
    const pA = new Promise<Response>(res => { resolveA = res; });
    const pB = new Promise<Response>(res => { resolveB = res; });
    let shotsCallCount = 0;
    fetchSpy.mockImplementation((url: string) => {
      if (url.includes('trash=1')) return Promise.resolve({ ok: false } as unknown as Response);
      shotsCallCount++;
      return shotsCallCount === 1 ? pA : pB; // call A fired first, call B fired second
    });

    const callA = loadData(); // fired first
    const callB = loadData(); // fired second, while A is still pending

    // B (the later-fired call) resolves first...
    resolveB(shotsResponse([shotB]));
    await callB;
    // ...and A's stale response arrives after — it must not clobber B's data.
    resolveA(shotsResponse([shotA]));
    await callA;

    expect(S.allShots).toEqual([shotB]);
  });
});

// #2464: a failed first load used to leave the shot page showing the HTML
// template's placeholders ("Profil-Name", "-") next to an empty chart.
describe('loadData failed load (#2464)', () => {
  interface FakeErrorHost { innerHTML: string; hidden: boolean }

  function errorDocument() {
    const elements: Record<string, FakeShotsElement | FakeErrorHost> = {
      shots:            { innerHTML: '<div class="loading-state">old</div>' },
      'empty-state':    { style: {} },
      'chart-area':     { style: { display: 'flex' } },
      shotsLoadError:   { innerHTML: '', hidden: true },
    };
    g.document = {
      getElementById: (id: string) => elements[id],
      querySelectorAll: () => [],
    };
    return {
      byId: (selector: string) => elements[selector.replace(/^#/, '')],
      shots: elements.shots as FakeShotsElement,
      chartArea: elements['chart-area'] as FakeShotsElement,
      emptyState: elements['empty-state'] as FakeShotsElement,
      host: elements.shotsLoadError as FakeErrorHost,
    };
  }

  beforeEach(() => {
    fetchSpy.mockReset();
    S.allShots = [];
    S.shots = [];
    S.activeMachineId = 999;
  });

  it('shows the error state with a reload button instead of the shot when the list answers an HTTP error', async () => {
    const dom = errorDocument();
    fetchSpy.mockResolvedValue({ ok: false, status: 500 } as unknown as Response);

    await loadData();

    expect(dom.host.hidden).toBe(false);
    expect(dom.host.innerHTML).toContain('HTTP 500');
    expect(dom.host.innerHTML).toContain('data-action="reload-data"');
    expect(dom.chartArea.style?.display).toBe('none');
    expect(dom.emptyState.style?.display).toBe('none');
    expect(dom.shots.innerHTML).toBe('');
  });

  it('shows the connection error with a reload button when the list request fails', async () => {
    const dom = errorDocument();
    fetchSpy.mockRejectedValue(new TypeError('Failed to fetch'));

    await loadData();

    expect(dom.host.hidden).toBe(false);
    expect(dom.host.innerHTML).toContain('No connection to the app');
    expect(dom.host.innerHTML).toContain('data-action="reload-data"');
    expect((dom.byId('#chart-area') as FakeShotsElement).style?.display).toBe('none');
  });

  it('explains a rate-limited list load and keeps the status as a small detail line (#2476)', async () => {
    const dom = errorDocument();
    fetchSpy.mockResolvedValue({ ok: false, status: 429 } as unknown as Response);

    await loadData();

    expect(dom.host.hidden).toBe(false);
    expect(dom.host.innerHTML).toContain(t('shots_load_error_title'));
    expect(dom.host.innerHTML).toContain(t('load_error_rate_limited'));
    expect(dom.host.innerHTML).toContain('<p class="load-error-detail">HTTP 429</p>');
    expect(dom.host.innerHTML).toContain('data-action="reload-data"');
    expect(dom.host.innerHTML).not.toContain('Error: HTTP');
  });

  it('hides the error state again after a successful reload', async () => {
    const dom = errorDocument();
    const host = dom.byId('#shotsLoadError') as FakeErrorHost;
    fetchSpy.mockResolvedValueOnce({ ok: false, status: 500 } as unknown as Response);
    await loadData();
    expect(host.hidden).toBe(false);

    fetchSpy.mockImplementation((url: string) => (url.includes('trash=1')
      ? Promise.resolve({ ok: false } as unknown as Response)
      : Promise.resolve(shotsResponse([shotA]))));
    await loadData();

    expect(host.hidden).toBe(true);
  });

  it('keeps a quiet reload from replacing the painted page with the error state', async () => {
    const dom = errorDocument();
    fetchSpy.mockResolvedValue({ ok: false, status: 500 } as unknown as Response);

    await loadData({ quiet: true });

    expect((dom.byId('#shotsLoadError') as FakeErrorHost).hidden).toBe(true);
    expect((dom.byId('#chart-area') as FakeShotsElement).style?.display).toBe('flex');
  });

  it('starts the shot header without template placeholder text', () => {
    const page = readFileSync(join(import.meta.dirname, '..', 'public-src', 'index.html'), 'utf8');
    expect(page).not.toContain('Profil-Name');
    expect(page).toContain('<h1 id="topTitle" class="settings-bar-title"></h1>');
    expect(page).toContain('<span id="machineSubtitle"></span>');
    expect(page).toContain('<div id="shotsLoadError" class="shots-load-error" role="alert" hidden></div>');
  });
});

// #2476: what failed, why and the way out, the status only as a detail line.
describe('load error messages (#2476)', () => {
  it('explains a 429 as too many requests and keeps the status as the detail', () => {
    expect(loadErrorText('list', 429)).toEqual({
      title: t('shots_load_error_title'),
      cause: t('load_error_rate_limited'),
      detail: 'HTTP 429',
    });
  });

  it('explains a request without an answer as a connection problem without a status', () => {
    expect(loadErrorText('list', null)).toEqual({ title: t('shots_load_error_title'), cause: t('conn_error'), detail: '' });
  });

  it('explains a 5xx as a problem in the app and any other status generically', () => {
    expect(loadErrorText('list', 503).cause).toBe(t('load_error_server'));
    expect(loadErrorText('list', 500).detail).toBe('HTTP 500');
    expect(loadErrorText('list', 404).cause).toBe(t('load_error_other'));
    expect(loadErrorText('list', 404).detail).toBe('HTTP 404');
  });

  it('names the shot data as what failed for a single shot', () => {
    expect(loadErrorText('shot', 429).title).toBe(t('shot_load_error_title'));
    expect(loadErrorText('shot', 429).title).not.toBe(t('shots_load_error_title'));
  });

  it('says it in English without a bare status code', () => {
    expect(t('load_error_rate_limited')).toBe('The app asked for data too often. Wait a minute, then reload.');
    expect(t('shots_load_error_title')).not.toContain('HTTP');
  });
});
