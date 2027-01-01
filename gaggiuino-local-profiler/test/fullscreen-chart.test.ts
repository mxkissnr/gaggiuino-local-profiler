import { describe, it, expect, vi } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.screen = {};
g.getComputedStyle = () => ({ getPropertyValue: () => '#000' });

interface Config { data: { datasets: { label?: string }[] }; options: { plugins: { tooltip: { callbacks: { title?: (c: unknown[]) => string } } } } }
const charts = vi.hoisted(() => [] as unknown[]);
vi.mock('chart.js/auto', () => ({
  default: class { data: unknown; canvas = { addEventListener() {} }; constructor(_c: unknown, config: { data: unknown }) { this.data = config.data; charts.push(config); } destroy() {} },
}));
const el = { classList: { add() {}, remove() {} }, style: {}, setAttribute() {}, addEventListener() {}, focus() {} };
const keys: ((e: { key: string; preventDefault: () => void }) => void)[] = [];
g.document = { addEventListener: (_: string, fn: (typeof keys)[number]) => { keys.push(fn); }, removeEventListener: () => { keys.pop(); }, activeElement: null, contains: () => false, getElementById: () => el, body: el, documentElement: el, querySelectorAll: () => [] };

const { S } = await import('../public-src/state/index.js');
const { openChartFullscreen, updatePQChart } = await import('../public-src/views/shots/charts.js');
const registry = await import('../public-src/state/charts.js');

const points = { timeInShot: [10, 20], pressure: [90, 80], pumpFlow: [20, 30], temperature: [930, 930] };

describe('fullscreen chart', () => {
  it('P/Q shows the compared shot too, both under the number the app shows', () => {
    S.currentLang = 'en';
    S.shots = [{ id: 20000001, nativeId: 1, datapoints: points }, { id: 20000002, nativeId: 2, datapoints: points }] as unknown as typeof S.shots;
    S.primaryShotId = 20000001;
    S.compareShotId = 20000002;
    S.currentChartTab = 'pq';

    updatePQChart();
    openChartFullscreen();

    for (const c of charts as Config[]) expect(c.data.datasets.map(d => d.label)).toEqual(['Shot 1', 'Shot 2']);
    expect(charts).toHaveLength(2);
  });

  it('the time tooltip speaks the chosen language', () => {
    registry.set('chart', { data: { datasets: [] }, destroy() {} } as unknown as Parameters<typeof registry.set>[1]);
    S.currentChartTab = 'zeit';
    openChartFullscreen();
    const title = (charts.at(-1) as Config).options.plugins.tooltip.callbacks.title!;
    expect(title([{ parsed: { x: 5 } }])).toMatch(/^Time: /);
  });

  it('closes on Escape', () => {
    openChartFullscreen();
    const removed: string[] = [];
    el.classList.remove = ((name: string) => { removed.push(name); }) as () => void;
    keys.at(-1)?.({ key: 'Escape', preventDefault() {} });
    expect(removed).toEqual(['open']);
    expect(keys).toHaveLength(0);
  });
});
