import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
import type { AnalyticsReport } from '../public-src/api/analytics.js';
import { localDecimal } from '../public-src/utils.js';

// The fixture is typed against the generated schema, so a drift between
// GET /api/analytics and AnalyticsReport fails the typecheck here.
const recipeStub = vi.hoisted(() => ({ value: null as AnalyticsReport['recipe'] | null }));
// The bean shelf renders the report's rows (#2320), so each counter test sets
// the rows it expects before loading the report.
const beansStub = vi.hoisted(() => ({ value: [] as AnalyticsReport['beans'] }));

vi.mock('../public-src/api/analytics.js', () => {
  return { getAnalytics: vi.fn((q: { days: number }) => Promise.resolve({
    summary: { shots: 3, avgScore: 80, delta: null, trendWarning: null },
    trend: { long: q.days === 90 || q.days === 0, avg: 80, points: [], days: [] },
    recipe: recipeStub.value ?? { dose: null, yield: null, ratio: null, ratioShots: 0, time: null, grindMin: null, grindMax: null },
    beans: beansStub.value,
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
    energy: null,
  } satisfies AnalyticsReport)) };
});

const beanRow = (name: string, shots: number): AnalyticsReport['beans'][number] => ({
  key: `name:${name.toLowerCase()}`,
  name,
  beanId: null,
  shots,
  avgScore: null,
  best: null,
  hundreds: 0,
  avgTime: null,
  firstGood: null,
  lastGrind: null,
  trend: null,
});

// Same headless harness as analytics-bean-shelf.test.ts / analytics-world-map-race.test.ts:
// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module load). vitest's node environment has no browser
// globals, so stub the minimum through a loose view of globalThis.
type Analytics = typeof import('../public-src/views/analytics.js');
let buildBeanShelf: Analytics['buildBeanShelf'];
let buildTrendChart: Analytics['buildTrendChart'];
let buildRecipeSummary: Analytics['buildRecipeSummary'];
let buildSummaryKpis: Analytics['buildSummaryKpis'];
let buildWorldMap: Analytics['buildWorldMap'];
let setAnalyticsFilter: Analytics['setAnalyticsFilter'];
type State = typeof import('../public-src/state/index.js');
let S: State['S'];
type AnalyticsShared = typeof import('../public-src/views/analytics/shared.js');
let analyticsShared: AnalyticsShared;
let loadAnalyticsReport: AnalyticsShared['loadAnalyticsReport'];
type AnalyticsApi = typeof import('../public-src/api/analytics.js');
let getAnalytics: AnalyticsApi['getAnalytics'];

interface ShotRow {
  id: number;
  timestamp: number;
  score: number | null;
  annotation: { coffee?: string | null; beanId?: number | null };
}

// Only the fields the builders read/write headlessly; the app compiles against
// the real DOM, so this fake needs the runtime shape, not the full interface.
interface FakeEl {
  textContent: string;
  innerHTML: string;
  open: boolean;
  style: { display: string };
  parentElement: FakeEl | null;
  addEventListener: () => void;
}

const g = globalThis as unknown as Record<string, unknown>;
const els: Record<string, FakeEl> = {};

function fakeEl(): FakeEl {
  return { textContent: '', innerHTML: '', open: false, style: { display: '' }, parentElement: null, addEventListener: () => {} };
}

const NOW = Math.floor(Date.now() / 1000);
const DAY = 86400;

const shot = (o: { timestamp: number; score?: number | null; coffee?: string }): ShotRow => ({
  id: o.timestamp,
  timestamp: o.timestamp,
  score: o.score ?? null,
  annotation: { coffee: o.coffee ?? 'Bean' },
});

beforeAll(async () => {
  g.localStorage ??= { getItem: () => null, setItem: () => {} };
  g.navigator ??= { language: 'en-US' };
  g.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  // `document` must NOT exist while the module graph loads: views/library/bags.ts
  // (imported via views/library/shelf.ts) registers a top-level pointerdown
  // listener behind a `typeof document !== 'undefined'` guard, so a partial
  // fake would be called before the tests set the elements they need.
  ({ buildBeanShelf, buildTrendChart, buildRecipeSummary, buildSummaryKpis, buildWorldMap, setAnalyticsFilter } =
    await import('../public-src/views/analytics.js'));
  ({ S } = await import('../public-src/state/index.js'));
  analyticsShared = await import('../public-src/views/analytics/shared.js');
  ({ loadAnalyticsReport } = analyticsShared);
  ({ getAnalytics } = await import('../public-src/api/analytics.js'));
  g.document = {
    getElementById: (id: string): FakeEl | null => els[id] ?? null,
    querySelectorAll: (): FakeEl[] => [],
    contains: (): boolean => false,
    createElement: (): FakeEl => fakeEl(),
  };
});

beforeEach(() => {
  for (const key of Object.keys(els)) delete els[key];
  S.shots = [];
  S.machines = [];
  S.activeMachineId = null;
  S.coffeeLibrary = { beans: [], grinders: [] };
  recipeStub.value = null;
  beansStub.value = [];
});


describe('analytics verdict machine scope (#1496)', () => {
  function scoreShots(): void {
    S.shots = [
      shot({ timestamp: NOW - DAY, score: 90, coffee: 'A' }),
      shot({ timestamp: NOW - 2 * DAY, score: 88, coffee: 'A' }),
    ] as unknown as typeof S.shots;
  }

  beforeEach(async () => {
    els.verdictTitle = fakeEl();
    els.verdictSub = fakeEl();
    els.verdictScore = fakeEl();
    // The verdict text carries the period, so pin it instead of inheriting
    // whatever the previous describe block left in the shared filter. Set the
    // fields directly so this does not also kick off a page rebuild.
    analyticsShared._pageFilter.days = 30;
    analyticsShared._pageFilter.query = '';
    scoreShots();
    await loadAnalyticsReport();
  });

  it('names "All machines" with two registered machines and no active one', () => {
    S.machines = [{ id: 1, name: 'Alpha' }, { id: 2, name: 'Beta' }];
    S.activeMachineId = 'all';
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).toContain('All machines');
  });

  it('names the active machine when one is selected', () => {
    S.machines = [{ id: 1, name: 'Alpha' }, { id: 2, name: 'Beta' }];
    S.activeMachineId = 2;
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).toContain('· Beta');
    expect(els.verdictSub!.textContent).not.toContain('Alpha');
  });

  it('falls back to "#<id>" when the active machine has no name', () => {
    S.machines = [{ id: 1, name: 'Alpha' }, { id: 2 }];
    S.activeMachineId = 2;
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).toContain('· #2');
  });

  it('adds no machine part with a single machine', () => {
    S.machines = [{ id: 1, name: 'Alpha' }];
    S.activeMachineId = 1;
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).not.toContain('Alpha');
    expect(els.verdictSub!.textContent).not.toContain('All machines');
    expect(els.verdictSub!.textContent).not.toContain('·');
  });

  it('renders the shot count, period and score from the Go report', () => {
    S.machines = [{ id: 1, name: 'Alpha' }];
    S.activeMachineId = 1;
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).toBe('3 shots in the last 30 days');
    expect(els.verdictScore!.textContent).toBe('80');
    expect(els.verdictTitle!.textContent).toBe('Your statistics.');
  });

  it('asks the API for the period, query and machine of the page filter', async () => {
    await loadAnalyticsReport();
    expect(getAnalytics).toHaveBeenLastCalledWith({ days: 30, query: '', machine: null });
  });

  it('redraws the verdict from the cached report without a new request', () => {
    expect(analyticsShared._analyticsReport()).not.toBeNull();
    els.verdictSub!.textContent = 'stale';
    buildSummaryKpis();
    expect(els.verdictSub!.textContent).toBe('3 shots in the last 30 days');
  });
});

describe('analytics period counters (#1496)', () => {
  // The shelf row count comes from the report since #2320, so the period
  // suffix and the count must both follow the mocked response.
  it('the bean shelf counter carries the count and the period, and follows the filter', async () => {
    els.beanShelf = fakeEl();
    els.beanShelfCount = fakeEl();

    setAnalyticsFilter({ days: 30 });
    beansStub.value = [beanRow('A', 2), beanRow('B', 1)];
    await loadAnalyticsReport();
    buildBeanShelf();
    expect(els.beanShelfCount.textContent).toBe('2 beans · 30 days');

    setAnalyticsFilter({ days: 7 });
    // rebuildAnalyticsPage() is async now, so the builder runs here directly.
    beansStub.value = [beanRow('A', 1)];
    await loadAnalyticsReport();
    buildBeanShelf();
    expect(els.beanShelfCount.textContent).toBe('1 bean · 7 days');

    // The all-time filter names its period instead of a day count, and the
    // count still follows the rows the report carries. Set the filter directly
    // so this step does not also kick off a page rebuild.
    analyticsShared._pageFilter.days = 0;
    beansStub.value = [beanRow('A', 2), beanRow('B', 2)];
    await loadAnalyticsReport();
    buildBeanShelf();
    expect(els.beanShelfCount.textContent).toBe('2 beans · all time');
  });

  it('leaves the bean shelf counter empty when there are no rows', async () => {
    els.beanShelf = fakeEl();
    els.beanShelfCount = fakeEl();
    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildBeanShelf();
    expect(els.beanShelfCount.textContent).toBe('');
  });

  it('the trend counter shows the period, and the 7-day average in the long view', async () => {
    els.trendCounter = fakeEl();
    const chart = fakeEl();
    const wrap = fakeEl();
    chart.parentElement = wrap;
    els.trendChart = chart;
    S.shots = [shot({ timestamp: NOW - DAY, score: 90, coffee: 'A' })] as unknown as typeof S.shots;

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildTrendChart();
    expect(els.trendCounter.textContent).toBe('30 days');
    // The mocked report carries no points, so the card shows the empty note
    // instead of a line drawn from the browser's shot list.
    expect(wrap.innerHTML).toContain('Not enough scored shots for trend.');

    setAnalyticsFilter({ days: 90 });
    await loadAnalyticsReport();
    buildTrendChart();
    expect(els.trendCounter.textContent).toBe('7-day average · 90 days');
  });

  it('the recipe and world map counters show the period only', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();
    els.worldMapCount = fakeEl();
    els.worldMapWrap = fakeEl();

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeCount.textContent).toBe('30 days');

    await buildWorldMap();
    expect(els.worldMapCount.textContent).toBe('30 days');
  });

  it('hides the recipe card when the report has no recipe rows', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeCard.style.display).toBe('none');
    expect(els.recipeRows.innerHTML).toBe('');
    expect(els.recipeCount.textContent).toBe('30 days');
  });

  it('draws the recipe rows from the Go report', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();
    recipeStub.value = { dose: 18, yield: 36, ratio: 2, ratioShots: 3, time: 27, grindMin: 12, grindMax: 15 };

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeCard.style.display).toBe('');
    expect(els.recipeRows.innerHTML).toContain('18.0 g → 36.0 g · 1:2.0 (3 shots)');
    expect(els.recipeRows.innerHTML).toContain('27 s');
    expect(els.recipeRows.innerHTML).toContain('12–15');

    recipeStub.value = { dose: 18, yield: 36, ratio: 2, ratioShots: 3, time: 27, grindMin: 8, grindMax: 8.4 };
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeRows.innerHTML).toContain(`8–${localDecimal(8.4)}`);
  });

  it('names how many shots the recipe ratio averages over (#2414)', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();
    recipeStub.value = { dose: 18.6, yield: 44.8, ratio: 5.2, ratioShots: 1, time: null, grindMin: null, grindMax: null };

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeRows.innerHTML).toContain('18.6 g → 44.8 g · 1:5.2 (1 shot)');
  });

  it('shows a dose without a yield alone (#2651)', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();
    recipeStub.value = { dose: 18, yield: null, ratio: null, ratioShots: 0, time: null, grindMin: null, grindMax: null };

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeCard.style.display).toBe('');
    expect(els.recipeRows.innerHTML).toContain('Dose');
    expect(els.recipeRows.innerHTML).toContain('18.0 g');
    expect(els.recipeRows.innerHTML).not.toContain('→');
    expect(els.recipeRows.innerHTML).not.toContain('1:');
  });

  it('shows a yield without a dose alone (#2651)', async () => {
    els.recipeRows = fakeEl();
    els.recipeCard = fakeEl();
    els.recipeCount = fakeEl();
    recipeStub.value = { dose: null, yield: 36, ratio: null, ratioShots: 0, time: null, grindMin: null, grindMax: null };

    setAnalyticsFilter({ days: 30 });
    await loadAnalyticsReport();
    buildRecipeSummary();
    expect(els.recipeCard.style.display).toBe('');
    expect(els.recipeRows.innerHTML).toContain('Yield');
    expect(els.recipeRows.innerHTML).toContain('36.0 g');
    expect(els.recipeRows.innerHTML).not.toContain('→');
    expect(els.recipeRows.innerHTML).not.toContain('1:');
  });
});
