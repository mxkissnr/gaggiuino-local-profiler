import { describe, it, expect, beforeEach, vi } from 'vitest';

// #1625 slice 7: small frontend fixes with pure, testable entry points —
// the German alias lookup normalisation and the .shot export of a grind setting of 0
// (the dial-in rounding case moved to Go with the rule, #2482). The download itself is not under
// test, so shareOrDownloadBlob is captured instead of writing a file (same
// approach as shot-export-grind.test.ts).

const mock = vi.hoisted(() => ({ blob: null as Blob | null }));

vi.mock('../public-src/utils.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/utils.js')>()),
  shareOrDownloadBlob: vi.fn((blob: Blob) => { mock.blob = blob; return Promise.resolve(); }),
}));

vi.mock('../public-src/shot-curves.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/shot-curves.js')>()),
  getShotCurve: vi.fn(() => Promise.resolve({ timeInShot: [], pressure: [] })),
}));

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { matchFlavors } = await import('../public-src/flavor-match.js');
const { S } = await import('../public-src/state/index.js');
const { exportShot } = await import('../public-src/views/shots/index.js');

describe('small frontend fixes (#1625, slice 7)', () => {
  it('matches a German alias whose table key keeps its umlaut', () => {
    expect(matchFlavors(['Geröstete Mandel']).matched.has('almond')).toBe(true);
  });

  describe('.shot export with a grind setting of 0', () => {
    beforeEach(() => { mock.blob = null; });

    it('keeps a stored 0 instead of dropping it', async () => {
      S.primaryShotId = 1;
      S.shots = [
        { id: 1, timestamp: 1700000000, profileName: 'Turbo', annotation: { grindSetting: 0 } },
      ];

      await exportShot();

      expect(mock.blob).not.toBeNull();
      expect(await mock.blob!.text()).toContain('grinder_setting {0}');
    });
  });
});
