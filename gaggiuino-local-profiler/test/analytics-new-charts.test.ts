import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
// load, same as best-grind-combo.test.ts) and calls window.calcShotScore /
// window.getShotData at runtime (mirroring main.ts's real window-exposure
// pattern) — stub a minimal scoring window here so shots carrying a plain
// .score field resolve without needing real datapoints.
//
// navigator.userAgent must contain 'Node.js': since this file (unlike
// world-map-antimeridian.test.ts) also stubs a `window` global, zrender's
// env detection (pulled in transitively by analytics.ts's now-bundled
// `echarts` import, see #509) takes the browser-UA-sniffing branch
// instead of its own headless-node short-circuit, and throws matching
// against an undefined UA otherwise.
type Analytics = typeof import('../public-src/views/analytics.js');
let _computeMachineComparison: Analytics['_computeMachineComparison'];

// views/analytics.ts's ShotRow interface isn't exported; derive it from a
// helper under test so the fixtures stay shape-checked against it.
type ShotRow = Parameters<Analytics['_computeMachineComparison']>[0][number];

interface ShotOverrides {
  id?: number | undefined;
  timestamp?: number | undefined;
  duration?: number | undefined;
  machineId?: number | null | undefined;
  score?: number | undefined;
  coffee?: string | null | undefined;
  beanId?: number | null | undefined;
  grindSetting?: string | number | null | undefined;
  datapoints?: { temperature?: (number | null)[]; targetTemperature?: (number | null)[] } | null | undefined;
}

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
      calcShotScore: (shot: ShotRow) => shot.score ?? null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  ({ _computeMachineComparison } = await import('../public-src/views/analytics.js'));
});

const shot = (overrides: ShotOverrides = {}): ShotRow => ({
  id: overrides.id ?? 1,
  timestamp: overrides.timestamp ?? 0,
  duration: overrides.duration ?? 280, // 28.0s
  ...(overrides.machineId !== undefined && { machineId: overrides.machineId }),
  score: overrides.score,
  annotation: { coffee: overrides.coffee, beanId: overrides.beanId, grindSetting: overrides.grindSetting },
  datapoints: overrides.datapoints,
});

describe('_computeMachineComparison (#394)', () => {
  const machines = [{ id: 1, name: 'Gaggiuino' }, { id: 2, name: 'GaggiMate Sim' }];

  it('groups shots by machineId (defaulting missing machineId to 1)', () => {
    const shots = [
      shot({ machineId: 1, score: 80 }),
      shot({ machineId: undefined, score: 90 }), // legacy shot, no machineId -> machine 1
      shot({ machineId: 2, score: 70 }),
    ];
    const rows = _computeMachineComparison(shots, machines);
    const m1 = rows.find(r => r.name === 'Gaggiuino');
    const m2 = rows.find(r => r.name === 'GaggiMate Sim');
    expect(m1?.count).toBe(2);
    expect(m1?.avgScore).toBe(85);
    expect(m2?.count).toBe(1);
    expect(m2?.avgScore).toBe(70);
  });

  it('computes average duration in seconds, ignoring near-zero noise durations', () => {
    const shots = [
      shot({ machineId: 1, duration: 280 }), // 28.0s
      shot({ machineId: 1, duration: 320 }), // 32.0s
      shot({ machineId: 1, duration: 10 }),  // 1.0s, filtered out as noise
    ];
    const rows = _computeMachineComparison(shots, machines);
    expect(rows.find(r => r.name === 'Gaggiuino')?.avgDuration).toBe(30);
  });

  it('computes temperature stability as the mean absolute deviation from target, in whole degrees', () => {
    const shots = [
      shot({
        machineId: 1,
        datapoints: {
          temperature:       [930, 935, 940], // 93.0, 93.5, 94.0 (x10-scaled)
          targetTemperature: [930, 930, 930], // 93.0 target throughout
        },
      }),
    ];
    const rows = _computeMachineComparison(shots, machines);
    // deviations: 0, 0.5, 1.0 -> mean 0.5
    expect(rows.find(r => r.name === 'Gaggiuino')?.avgStability).toBe(0.5);
  });

  it('ignores 0.0 °C dropout samples in the stability fallback (#1688)', () => {
    const shots = [
      shot({
        machineId: 1,
        datapoints: {
          temperature:       [930, 0, 935, 0, 940], // isolated dropouts to 0.0 °C
          targetTemperature: [930, 930, 930, 930, 930],
        },
      }),
    ];
    const rows = _computeMachineComparison(shots, machines);
    // deviations 0, 0.5, 1.0 -> mean 0.5, the two 0.0 samples are dropped.
    expect(rows.find(r => r.name === 'Gaggiuino')?.avgStability).toBe(0.5);
  });

  it('returns null stability/duration/score for a machine with no shots', () => {
    const shots = [shot({ machineId: 1, score: 80 })];
    const rows = _computeMachineComparison(shots, machines);
    const m2 = rows.find(r => r.name === 'GaggiMate Sim');
    expect(m2).toMatchObject({ count: 0, avgScore: null, avgDuration: null, avgStability: null });
  });
});
