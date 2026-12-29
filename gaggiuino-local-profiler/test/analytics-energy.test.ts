import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
import type { ChartConfiguration } from 'chart.js';
import type { AnalyticsReport } from '../public-src/api/analytics.js';

// #2511: the Energy section only draws what the Go report serves.
const reportStub = vi.hoisted(() => ({ value: null as { energy: unknown } | null }));
const charts = vi.hoisted(() => [] as unknown[]);
vi.mock('chart.js/auto', () => ({ default: class { constructor(_c: unknown, config: unknown) { charts.push(config); } destroy(): void {} } }));
vi.mock('../public-src/views/analytics/shared.js', () => ({
  _analyticsReport: () => reportStub.value,
  _chartCanvas: () => ({}),
  _counterText: (s: string) => s,
  _dateFromKey: (k: string) => new Date(`${k}T00:00:00`),
  _mutedTickColor: () => '#888',
}));

let mod: typeof import('../public-src/views/analytics/energy.js');
let S: (typeof import('../public-src/state/index.js'))['S'];
const els: Record<string, { style: { display: string }; textContent: string }> = {};

beforeAll(async () => {
  const def = (k: string, value: unknown): void => { Object.defineProperty(globalThis, k, { value, configurable: true, writable: true }); };
  def('localStorage', { getItem: () => null, setItem: () => {} });
  def('navigator', { language: 'en-US' });
  def('document', { documentElement: {}, getElementById: (id: string) => els[id] ?? null });
  def('getComputedStyle', () => ({ getPropertyValue: () => '' }));
  mod = await import('../public-src/views/analytics/energy.js');
  S = (await import('../public-src/state/index.js')).S;
});

beforeEach(() => {
  S.currentLang = 'en';
  charts.length = 0;
  for (const id of ['analyticsEnergyCard', 'analyticsEnergySum', 'analyticsEnergyCount']) els[id] = { style: { display: 'none' }, textContent: '' };
});

describe('Energy section (#2511)', () => {
  it('stays hidden when no machine reported energy', () => {
    els.analyticsEnergyCard!.style.display = '';
    reportStub.value = { energy: null };
    mod.buildEnergy();
    expect(els.analyticsEnergyCard!.style.display).toBe('none');
    expect(charts).toHaveLength(0);
  });

  it('shows the total with its cost and one bar per served day or week', () => {
    const energy: AnalyticsReport['energy'] = { wh: 1240, costEur: 0.36, bucket: 'week', bars: [
      { start: '2026-12-14', wh: 1000, costEur: 0.29 }, { start: '2026-12-21', wh: 240, costEur: 0.07 },
    ] };
    reportStub.value = { energy };
    mod.buildEnergy();
    expect(els.analyticsEnergyCard!.style.display).toBe('');
    expect(els.analyticsEnergySum!.textContent).toContain('1.24 kWh');
    expect(els.analyticsEnergySum!.textContent).toContain('0.36');
    expect(els.analyticsEnergyCount!.textContent).toBe('per week');
    expect((charts[0] as ChartConfiguration<'bar'>).data.datasets[0]!.data).toEqual([1, 0.24]);
  });

  it('shows the energy alone without a price', () => {
    expect(mod.energySumText(1240, null)).toBe('1.24 kWh');
  });

  it('shows small totals in Wh and stays in kWh from 0 Wh and 10 Wh on', () => {
    expect(mod.energySumText(4.2, null)).toBe('4.2 Wh');
    expect(mod.energySumText(0, null)).toBe('0.00 kWh');
    expect(mod.energySumText(10, null)).toBe('0.01 kWh');
  });

  it('shows a sub-cent cost with two significant digits instead of 0.00', () => {
    expect(mod.energySumText(4.2, 0.0012)).not.toContain('0.00');
  });
});
