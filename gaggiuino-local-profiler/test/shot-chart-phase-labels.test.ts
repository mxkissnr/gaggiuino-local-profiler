import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import type { Chart } from 'chart.js';
import { phasePlugin, type GmPhaseRange } from '../public-src/constants.js';

// #2309: with many short phases the rotated labels on the shot chart stacked
// on top of each other. The plugin now skips a label whose centre sits too
// close to the last drawn one; dividers and shading stay.

interface DrawnLabel { text: string; x: number }

function fakeChart(pxPerSecond: number): {
  chart: { chartArea: { top: number; bottom: number; left: number; right: number }; scales: { x: { getPixelForValue: (t: number) => number } }; ctx: Record<string, unknown> };
  labels: DrawnLabel[];
  ctx: Record<string, unknown> & { moveTo: ReturnType<typeof vi.fn> };
} {
  const labels: DrawnLabel[] = [];
  let lastX = 0;
  const ctx = {
    font: '', fillStyle: '', strokeStyle: '', lineWidth: 1, textAlign: '', textBaseline: '',
    save: vi.fn(), restore: vi.fn(),
    beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), stroke: vi.fn(),
    setLineDash: vi.fn(), rotate: vi.fn(),
    measureText: (s: string) => ({ width: s.length * 5 }),
    translate: (x: number) => { lastX = x; },
    fillText: (text: string) => { labels.push({ text, x: lastX }); },
  };
  const chart = {
    chartArea: { top: 0, bottom: 200, left: 0, right: 400 },
    scales: { x: { getPixelForValue: (t: number) => t * pxPerSecond } },
    ctx,
  };
  return { chart, labels, ctx };
}

function draw(chart: unknown, phases: GmPhaseRange[]): void {
  phasePlugin.afterDatasetsDraw?.(chart as unknown as Chart, {} as never, { gaggimatePhases: phases });
}

const phase = (name: string, t0: number, t1: number, phaseType = 'brew'): GmPhaseRange =>
  ({ name, phaseType, t0, t1 });

describe('phase labels do not overlap (#2309)', () => {
  beforeEach(() => {
    vi.stubGlobal('document', { documentElement: { dataset: {} } });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('skips a phase label that would overlap the one before it', () => {
    const { chart, labels } = fakeChart(10);
    draw(chart, [
      phase('Bloom', 0, 3, 'preinfusion'),
      phase('Fill', 3, 4.2),
      phase('Soak', 4.2, 5.4),
      phase('Extraction', 5.4, 30),
    ]);
    expect(labels.map(l => l.text)).toEqual(['Bloom', 'Fill', 'Extraction']);
    for (let i = 1; i < labels.length; i++) {
      expect(labels[i]!.x - labels[i - 1]!.x).toBeGreaterThanOrEqual(14);
    }
  });

  it('keeps every divider when a label is skipped', () => {
    const { chart, ctx } = fakeChart(10);
    draw(chart, [
      phase('Bloom', 0, 3, 'preinfusion'),
      phase('Fill', 3, 4.2),
      phase('Soak', 4.2, 5.4),
      phase('Extraction', 5.4, 30),
    ]);
    expect(ctx.moveTo).toHaveBeenCalledTimes(3);
  });

  it('draws every label when the phases are wide enough', () => {
    const { chart, labels } = fakeChart(10);
    draw(chart, [phase('A', 0, 10), phase('B', 10, 20), phase('C', 20, 30)]);
    expect(labels.map(l => l.text)).toEqual(['A', 'B', 'C']);
    expect(labels.map(l => l.x)).toEqual([10, 110, 210]);
  });
});
