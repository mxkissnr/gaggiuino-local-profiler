import { describe, it, expect, vi } from 'vitest';
import { installBootStubs } from './helpers/boot-stub-dom.js';

// #2628: the open shot and the library load side by side, and the shot list
// (over 100 KB) is requested only after both. Boots the real main.ts.

describe('boot loads the open shot first (#2628)', () => {
  it('requests the last opened shot before the shot list, and each once', async () => {
    const { doc, requested } = installBootStubs({
      bodies: {
        'api/shots/7': { id: 7, machineId: 1, timestamp: 1700000000, datapoints: {}, previousShot: null },
        'api/shots': { shots: [{ id: 7, machineId: 1, timestamp: 1700000000 }], nextCursor: null, hasMore: false },
      },
    });
    const g = globalThis as unknown as Record<string, unknown>;
    g.Option = class {}; // the annotation panel fills its selects
    const store = new Map<string, string>([['glp_primaryShotId', '7']]);
    g.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => { store.set(k, v); },
      removeItem: (k: string) => { store.delete(k); },
    };

    await import('../public-src/main.js');
    const { S } = await import('../public-src/state/index.js');
    doc.dispatchEvent(new Event('DOMContentLoaded'));

    await vi.waitFor(() => expect(requested).toContain('api/shots'), { timeout: 20000 });
    const at = (path: string): number => requested.indexOf(path);
    expect(at('api/shots/7')).toBeGreaterThan(-1);
    expect(at('api/shots/7')).toBeLessThan(at('api/shots'));
    expect(at('api/library')).toBeLessThan(at('api/shots'));
    expect(S.shots.map(s => s.id)).toEqual([7]);
    await vi.waitFor(() => expect(S.allShotsLoaded).toBe(true), { timeout: 20000 });
    expect(S.allShots.map(s => s.id)).toEqual([7]);
    expect(requested.filter(p => p === 'api/shots/7')).toHaveLength(1);
  }, 30_000);
});
