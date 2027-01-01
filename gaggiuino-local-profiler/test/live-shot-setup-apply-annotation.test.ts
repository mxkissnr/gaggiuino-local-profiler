// Covers _applyLiveSetupToShot's three review-driven fixes (live-shot-setup
// PR): (1) the post-brew shot is picked by machine + id watermark, not
// S.shots[length-1] (the multi-machine scalar-bug class), (2) the annotate
// payload only carries fields the draft actually set, and (3) a shot that
// already has an annotation (e.g. #654 shot-defaults auto-fill, which can
// land before this 4s-delayed apply runs) is left alone instead of
// clobbered. Driven end-to-end through the exported fetchLiveData(), the
// only path that reaches the private _applyLiveSetupToShot — same
// apiFetch-mocking/fake-document harness as
// test/live-stream-sse-fallback-gating.test.ts.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import type { ShotMeta } from '../public-src/state/index.js';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge the sibling live tests use).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

// #1958 slice 4: the client skips the SSE echo of its own write, so the bean's
// stock (changed by the applied dose) only refreshes through an explicit
// library reload.
const loadLibrarySpy = vi.fn((): Promise<void> => Promise.resolve());

const getLiveDataMock = vi.fn();
vi.mock('../public-src/api/system.js', () => ({
  getLiveData: (...args: unknown[]) => getLiveDataMock(...args) as unknown,
  getPreheat: () => Promise.resolve({ ok: false, status: 500, json: () => ({}) }),
}));

const annotateShotMock = vi.fn((..._args: unknown[]) => Promise.resolve({ ok: true }));
// #2428: the live strip asks for the shot's verdict once the shot is there.
const getShotAdviceMock = vi.fn((..._args: unknown[]) => Promise.resolve(null as unknown));
vi.mock('../public-src/api/shots.js', () => ({
  annotateShot: (...args: unknown[]) => annotateShotMock(...args) as unknown,
  getShotAdvice: (...args: unknown[]) => getShotAdviceMock(...args) as unknown,
}));

// #1613: autoApplyRefShot() -> _applyRefShotById() -> getShotCurve(); mocked so
// the SSE brew-start assertion can count how many times the auto-apply ran
// without a real curve fetch (the live chart is never initialised here, so
// _applyRefDatasets no-ops).
const getShotCurveMock = vi.fn((..._args: unknown[]) => Promise.resolve({}));
vi.mock('../public-src/shot-curves.js', () => ({
  getShotCurve: (...args: unknown[]) => getShotCurveMock(...args) as unknown,
  // #2312: the reference phases read the served metrics of the same shot.
  getShotMetrics: () => null,
}));

let shotDefaults: Record<string, unknown> = {};
vi.mock('../public-src/views/shots/annotation.js', () => ({
  _applyShotDefaults: () => shotDefaults,
  renderGrinderField: () => {},
  getGrinderFieldValue: () => '',
  handleGrinderFieldChange: () => {},
  _renderBeanSelect: () => {},
  _renderBasketSelect: () => {},
  _renderPuckScreenSelect: () => {},
  _renderRecipeSelect: () => {},
}));

const { S } = await import('../public-src/state/index.js');
const { fetchLiveData, handleLiveSnapshotEvent, dismissLiveQuickRating, renderLiveQuickRating } = await import('../public-src/views/live.js');

// The DOM stand-in these tests touch: only the members the live view reads
// off each element.
interface FakeElement {
  className: string;
  textContent: string;
  style: Record<string, string>;
  value: string;
  classList: { add: () => void; remove: () => void; contains: () => boolean; toggle: () => void };
  querySelector: () => null;
  addEventListener: () => void;
  removeEventListener: () => void;
  setAttribute: () => void;
  selectedOptions: { dataset: Record<string, string> }[];
}

function makeFakeDocument() {
  const registry = new Map<string, FakeElement>();
  function makeElement(): FakeElement {
    return {
      className: '', textContent: '', style: {}, value: '',
      classList: { add() {}, remove() {}, contains: () => false, toggle() {} },
      querySelector: () => null,
      addEventListener() {},
      removeEventListener() {},
      setAttribute() {},
      selectedOptions: [],
    };
  }
  return {
    getElementById: (id: string): FakeElement => {
      if (!registry.has(id)) registry.set(id, makeElement());
      return registry.get(id)!;
    },
  };
}

interface LiveBody {
  isLive?: boolean;
  seq?: number;
  profileName?: string | null;
  isSteaming?: boolean;
  steamSeq?: number;
  isFlushing?: boolean;
  flushSeq?: number;
}

function liveDataResponse(body: LiveBody) {
  return Promise.resolve({ ok: true, json: () => body });
}

function draftKey(machineId: number | null): string {
  return `glp_live_shot_setup_${machineId ?? 'default'}`;
}

describe('_applyLiveSetupToShot (via fetchLiveData brew-end transition)', () => {
  let draftStore: Record<string, string>;

  beforeEach(() => {
    vi.useFakeTimers();
    getLiveDataMock.mockReset();
    annotateShotMock.mockClear();
    g.document = makeFakeDocument();

    draftStore = {};
    g.localStorage = {
      getItem: (key: string) => (key in draftStore ? draftStore[key] : null),
      setItem: (key: string, value: string) => { draftStore[key] = value; },
      removeItem: (key: string) => { delete draftStore[key]; },
    };

    S.activeMachineId = 1;
    S.currentLang = 'en';
    S.liveWasLive = true; // simulate a brew already in progress
    S.liveLastSeq = 0;
    loadLibrarySpy.mockClear();
    window.loadLibrary = loadLibrarySpy;
    S.shots = [
      { id: 10, machineId: 1, timestamp: 0, annotation: {} },
      { id: 11, machineId: 2, timestamp: 0, annotation: {} }, // other machine, higher id — must never be picked for machine 1
    ];
  });

  async function triggerBrewEnd({ newShotsAfterSync }: { newShotsAfterSync: ShotMeta[] }) {
    window.loadData = () => { S.shots = newShotsAfterSync; return Promise.resolve(); };
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, seq: 1, profileName: null }));
    await fetchLiveData();
    await vi.advanceTimersByTimeAsync(4000);
  }

  it('picks the newest shot for the active machine by id watermark, not the array-last shot overall', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 11, machineId: 2, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} }, // the real new brew shot, machine 1
        { id: 13, machineId: 2, timestamp: 0, annotation: {} }, // synced after it, but a different machine — must be ignored
      ],
    });

    expect(annotateShotMock).toHaveBeenCalledTimes(1);
    expect(annotateShotMock.mock.calls[0]?.[0]).toBe(12);
  });

  it('sends only the fields the draft actually set, not every field with empty/null defaults', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero', grindSetting: '4.2' });

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    expect(annotateShotMock).toHaveBeenCalledTimes(1);
    const payload = annotateShotMock.mock.calls[0]?.[1] as Record<string, unknown>;
    expect(payload).toEqual({ grinder: 'Niche Zero', grindSetting: '4.2' });
    expect(payload).not.toHaveProperty('coffee');
    expect(payload).not.toHaveProperty('dose');
    expect(payload).not.toHaveProperty('beanId');
  });

  // #2583
  it('fills the fields the draft leaves open with the shot defaults, and keeps a cleared field empty', async () => {
    shotDefaults = { coffee: 'Default bean', beanId: 9, dose: 18, basketId: 5, puckScreenId: 6, grinder: 'K6', drinkType: 'espresso' };
    draftStore[draftKey(1)] = JSON.stringify({ coffee: 'Bean', beanId: 3, puckScreenId: null });
    try {
      await triggerBrewEnd({
        newShotsAfterSync: [
          { id: 10, machineId: 1, timestamp: 0, annotation: {} },
          { id: 12, machineId: 1, timestamp: 0, annotation: {} },
        ],
      });
    } finally { shotDefaults = {}; }
    expect(annotateShotMock.mock.calls[0]?.[1]).toEqual({ coffee: 'Bean', beanId: 3, dose: 18, basketId: 5, grinder: 'K6', drinkType: 'espresso' });
  });

  it('does not overwrite a shot that already has an annotation (e.g. #654 shot-defaults)', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: { coffee: 'Already set by shot defaults' } },
      ],
    });

    expect(annotateShotMock).not.toHaveBeenCalled();
  });

  it('sends nothing when the draft is empty', async () => {
    // No draft written to draftStore at all for this machine; defaults alone
    // stay a suggestion in the shot's notes.
    shotDefaults = { dose: 18 };
    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    shotDefaults = {};
    expect(annotateShotMock).not.toHaveBeenCalled();
  });

  // #1958: this page's own annotate write is not echoed back over SSE, so the
  // bean's remainingG would stay stale after the dose was booked off it.
  it('reloads the library once after a successful apply', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ coffee: 'Bean', beanId: 3, dose: 18 });

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    expect(loadLibrarySpy).toHaveBeenCalledTimes(1);
  });

  it('does not reload the library when the annotate call fails', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ coffee: 'Bean', beanId: 3, dose: 18 });
    annotateShotMock.mockImplementationOnce(() => Promise.reject(new Error('rejected')));

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    expect(loadLibrarySpy).not.toHaveBeenCalled();
  });

  // #1120 review: the draft only applies to a finished BREW. A steam/flush
  // session shares the "was live, now idle" shape but is a different mode
  // (isSteaming/isFlushing, not isLive), so its finish must never annotate.
  it('does not send an annotation when a steam session — not a brew — finishes', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });

    // Steam session live: msg.isLive (brew) stays false, msg.isSteaming set.
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, isSteaming: true, steamSeq: 0, seq: 0 }));
    await fetchLiveData();

    // It finishes: the brew seq advances and a session was on screen, but the
    // brew-only gate must keep the draft from being applied.
    S.liveWasLive = true;
    window.loadData = () => {
      S.shots = [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ];
      return Promise.resolve();
    };
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, isSteaming: false, steamSeq: 1, seq: 1 }));
    await fetchLiveData();
    await vi.advanceTimersByTimeAsync(4000);

    expect(annotateShotMock).not.toHaveBeenCalled();
  });

  it('does not send an annotation when a flush session — not a brew — finishes', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });

    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, isFlushing: true, flushSeq: 0, seq: 0 }));
    await fetchLiveData();

    S.liveWasLive = true;
    window.loadData = () => {
      S.shots = [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ];
      return Promise.resolve();
    };
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, isFlushing: false, flushSeq: 1, seq: 1 }));
    await fetchLiveData();
    await vi.advanceTimersByTimeAsync(4000);

    expect(annotateShotMock).not.toHaveBeenCalled();
  });
});

// #1613: the same brew-start/brew-end transitions must also run when the
// payload arrives over SSE (handleLiveSnapshotEvent) -- the path that calls
// handleLiveData directly, skipping fetchLiveData. SSE is the default
// transport, so before the fix the reference shot was never auto-picked and
// the pre-shot draft never written for most users.
describe('live transitions run on the SSE path too (#1613)', () => {
  let draftStore: Record<string, string>;

  beforeEach(() => {
    vi.useFakeTimers();
    annotateShotMock.mockClear();
    getShotCurveMock.mockClear();
    g.document = makeFakeDocument();

    draftStore = {};
    g.localStorage = {
      getItem: (key: string) => (key in draftStore ? draftStore[key] : null),
      setItem: (key: string, value: string) => { draftStore[key] = value; },
      removeItem: (key: string) => { delete draftStore[key]; },
    };

    S.activeMachineId = 1;
    S.currentLang = 'en';
    S.liveWasLive = false;
    S.liveLastSeq = 0;
    S.refShotId = null;
    S.shots = [
      { id: 10, machineId: 1, timestamp: 1, annotation: {}, profileName: 'X', hasChartData: true },
    ];
  });

  it('auto-applies the reference shot at brew start and applies the draft at brew end, once each', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });

    // Idle first, so the brew start below is a real idle -> live transition.
    handleLiveSnapshotEvent({ isLive: false, seq: 0 });
    expect(getShotCurveMock).not.toHaveBeenCalled();

    // Brew starts: the reference shot for the profile is picked, exactly once.
    handleLiveSnapshotEvent({ isLive: true, profileName: 'X', seq: 1 });
    expect(getShotCurveMock).toHaveBeenCalledTimes(1);
    expect(S.refShotId).toBe(10);

    // A second live message must not re-run the start transition.
    handleLiveSnapshotEvent({ isLive: true, profileName: 'X', seq: 2 });
    expect(getShotCurveMock).toHaveBeenCalledTimes(1);

    // Brew ends: the draft is applied to the freshly-synced shot after 4s.
    window.loadData = () => {
      S.shots = [
        { id: 10, machineId: 1, timestamp: 1, annotation: {}, profileName: 'X', hasChartData: true },
        { id: 12, machineId: 1, timestamp: 2, annotation: {}, profileName: 'X', hasChartData: true },
      ];
      return Promise.resolve();
    };
    handleLiveSnapshotEvent({ isLive: false, seq: 3 });
    await vi.advanceTimersByTimeAsync(4000);

    expect(annotateShotMock).toHaveBeenCalledTimes(1);
    expect(annotateShotMock.mock.calls[0]?.[0]).toBe(12);
  });
});

// #2226: the strip under the finished curve belongs to the shot the brew just
// produced, and disappears on the next brew start or on Later/Done.
describe('quick rating strip after a brew (#2226)', () => {
  let draftStore: Record<string, string>;

  beforeEach(() => {
    vi.useFakeTimers();
    getLiveDataMock.mockReset();
    annotateShotMock.mockClear();
    getShotAdviceMock.mockReset();
    getShotAdviceMock.mockImplementation(() => Promise.resolve(null));
    g.document = makeFakeDocument();

    draftStore = {};
    g.localStorage = {
      getItem: (key: string) => (key in draftStore ? draftStore[key] : null),
      setItem: (key: string, value: string) => { draftStore[key] = value; },
      removeItem: (key: string) => { delete draftStore[key]; },
    };

    S.activeMachineId = 1;
    S.currentLang = 'en';
    S.liveWasLive = true; // simulate a brew already in progress
    S.liveLastSeq = 0;
    S.shots = [
      { id: 10, machineId: 1, timestamp: 0, annotation: {} },
      { id: 11, machineId: 2, timestamp: 0, annotation: {} },
    ];
  });

  async function triggerBrewEnd({ newShotsAfterSync }: { newShotsAfterSync: ShotMeta[] }) {
    window.loadData = () => { S.shots = newShotsAfterSync; return Promise.resolve(); };
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, seq: 1, profileName: null }));
    await fetchLiveData();
    await vi.advanceTimersByTimeAsync(4000);
  }

  function host() {
    return document.getElementById('liveQuickRating') as unknown as { style: Record<string, string>; innerHTML?: string };
  }

  it('shows the strip for the shot the brew produced', async () => {
    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    expect(host().style.display).toBe('');
    expect(host().innerHTML).toContain('data-shot-id="12"');
    expect(host().innerHTML).toContain('quick-rate-dismiss');
  });

  it('hides the strip when the next brew starts', async () => {
    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });
    expect(host().style.display).toBe('');

    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: true, seq: 2, profileName: null }));
    await fetchLiveData();
    expect(host().style.display).toBe('none');
  });

  it('Later hides the strip', async () => {
    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });

    dismissLiveQuickRating();
    expect(host().style.display).toBe('none');
  });

  // #2270: a slow import finishes after the 4 s look. The Live view looks
  // again at 8 and 12 s, and stops after three tries without a shot.
  it('shows the strip when the shot arrives on the second look (#2270)', async () => {
    draftStore[draftKey(1)] = JSON.stringify({ grinder: 'Niche Zero' });
    let loadDataCalls = 0;
    window.loadData = () => {
      loadDataCalls += 1;
      S.shots = loadDataCalls >= 2
        ? [
          { id: 10, machineId: 1, timestamp: 0, annotation: {} },
          { id: 12, machineId: 1, timestamp: 0, annotation: {} },
        ]
        : [{ id: 10, machineId: 1, timestamp: 0, annotation: {} }];
      return Promise.resolve();
    };
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, seq: 1, profileName: null }));
    await fetchLiveData();

    // First look, 4 s after the brew end: the import has not landed yet.
    await vi.advanceTimersByTimeAsync(4000);
    expect(loadDataCalls).toBe(1);
    expect(host().innerHTML ?? '').not.toContain('data-shot-id="12"');
    expect(annotateShotMock).not.toHaveBeenCalled();

    // Second look, 8 s: the shot is there, so the strip shows and stops looking.
    await vi.advanceTimersByTimeAsync(4000);
    expect(loadDataCalls).toBe(2);
    expect(host().innerHTML ?? '').toContain('data-shot-id="12"');
    expect(annotateShotMock.mock.calls[0]?.[0]).toBe(12);

    await vi.advanceTimersByTimeAsync(4000);
    expect(loadDataCalls).toBe(2);
  });

  it('stops looking after three tries (#2270)', async () => {
    const loadData = vi.fn(() => Promise.resolve());
    window.loadData = loadData;
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, seq: 1, profileName: null }));
    await fetchLiveData();

    await vi.advanceTimersByTimeAsync(20000);
    expect(loadData).toHaveBeenCalledTimes(3);
    expect(host().innerHTML ?? '').not.toContain('data-shot-id');
    expect(annotateShotMock).not.toHaveBeenCalled();

    // No fourth look, ever.
    await vi.advanceTimersByTimeAsync(20000);
    expect(loadData).toHaveBeenCalledTimes(3);
  });

  it('a new brew stops the lookups of the finished one (#2270)', async () => {
    window.loadData = () => Promise.resolve();
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: false, seq: 1, profileName: null }));
    await fetchLiveData();

    // The next brew starts before the second look fires.
    await vi.advanceTimersByTimeAsync(4000);
    getLiveDataMock.mockReturnValue(liveDataResponse({ isLive: true, seq: 2, profileName: null }));
    await fetchLiveData();

    await vi.advanceTimersByTimeAsync(20000);
    expect(annotateShotMock).not.toHaveBeenCalled();
  });

  // #2428: the server's score and grind verdict head the strip.
  it("shows the shot's score and the server's verdict above the strip (#2428)", async () => {
    getShotAdviceMock.mockImplementation(() => Promise.resolve({
      verdict: { type: 'finer', icon: 'finer', text: 'Grind finer' }, comparative: null, compare: null,
    }));

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {}, score: 82 },
      ],
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(getShotAdviceMock).toHaveBeenCalledWith(12, 'en');
    const markup = host().innerHTML ?? '';
    expect(markup).toContain('live-shot-verdict');
    expect(markup).toContain('>82<');
    expect(markup).toContain('score-');
    expect(markup).toContain('Grind finer');
    expect(markup.indexOf('live-shot-verdict')).toBeLessThan(markup.indexOf('data-shot-id="12"'));
  });

  it('says that the verdict failed to load when there is no answer (#2615)', async () => {
    await triggerBrewEnd({ newShotsAfterSync: [{ id: 12, machineId: 1, timestamp: 0, annotation: {} }] });
    await vi.advanceTimersByTimeAsync(0);
    expect(host().innerHTML).toContain('The verdict could not be loaded.');
  });

  it("shows a dash and the no-verdict text when the server has neither (#2428)", async () => {
    getShotAdviceMock.mockImplementation(() => Promise.resolve({ verdict: null, comparative: null, compare: null }));
    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {} },
      ],
    });
    await vi.advanceTimersByTimeAsync(0);

    const markup = host().innerHTML ?? '';
    expect(markup).toContain('>\u2013<');
    expect(markup).toContain('Not enough data yet for a verdict.');
  });

  it("asks for the verdict again after a taste tag (#2428)", async () => {
    getShotAdviceMock.mockImplementation(() => Promise.resolve({
      verdict: { type: 'finer', icon: 'finer', text: 'Grind finer' }, comparative: null, compare: null,
    }));

    await triggerBrewEnd({
      newShotsAfterSync: [
        { id: 10, machineId: 1, timestamp: 0, annotation: {} },
        { id: 12, machineId: 1, timestamp: 0, annotation: {}, score: 82 },
      ],
    });
    await vi.advanceTimersByTimeAsync(0);
    expect(getShotAdviceMock).toHaveBeenCalledTimes(1);

    const row = S.shots.find(s => s.id === 12);
    row!.annotation = { tasteTag: 'sour' };
    renderLiveQuickRating();
    await vi.advanceTimersByTimeAsync(0);

    expect(getShotAdviceMock).toHaveBeenCalledTimes(2);
    expect(getShotAdviceMock.mock.calls[0]?.[0]).toBe(12);
    expect(getShotAdviceMock.mock.calls[1]?.[0]).toBe(12);

    renderLiveQuickRating();
    await vi.advanceTimersByTimeAsync(0);
    expect(getShotAdviceMock).toHaveBeenCalledTimes(2);
  });
});
