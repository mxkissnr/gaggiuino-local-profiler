import { describe, it, expect, vi } from 'vitest';

// A shot without stored phases exports a profile rebuilt from its target
// pressure. Its phases must be pressure phases (1): as flow phases (0) 9 bar
// became 9 ml/s on the machine.

const mock = vi.hoisted(() => ({ blob: null as Blob | null }));

vi.mock('../public-src/utils.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/utils.js')>()),
  shareOrDownloadBlob: vi.fn((blob: Blob) => { mock.blob = blob; return Promise.resolve(); }),
}));

vi.mock('../public-src/shot-curves.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/shot-curves.js')>()),
  getShotCurve: vi.fn(() => Promise.resolve({
    timeInShot: [0, 50, 100, 200, 300],
    targetPressure: [20, 30, 90, 90, 90],
  })),
}));

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { exportProfile } = await import('../public-src/views/shots/export.js');

describe('profile export of a shot without stored phases', () => {
  it('writes preinfusion and extraction as pressure phases', async () => {
    S.primaryShotId = 1;
    S.shots = [{ id: 1, timestamp: 1700000000, profileName: 'Turbo', annotation: {} }];

    await exportProfile();

    const out = JSON.parse(await mock.blob!.text()) as { phases: { type: number; target: { end: number } }[] };
    expect(out.phases.map(p => [p.type, p.target.end])).toEqual([[1, 3], [1, 9]]);
  });
});
