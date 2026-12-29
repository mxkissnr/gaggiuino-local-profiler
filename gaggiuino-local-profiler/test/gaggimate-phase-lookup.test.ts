import { describe, it, expect, beforeEach, vi } from 'vitest';
import type { ShotRow } from '../public-src/views/shots/shared.js';

// shots/index.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/shots-load-data-race.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

vi.mock('../public-src/components/toast.js', () => ({ showToast: vi.fn() }));

const { S } = await import('../public-src/state/index.js');
const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');
const { _loadGmPhases } = await import('../public-src/views/shots/index.js');

const phasesBody = {
  phases: [
    { name: 'Preinfusion', phase: 'preinfusion', duration: 5 },
    { name: 'Brew', phase: 'brew', duration: 25 },
  ],
};

function jsonResponse(body: unknown): Response {
  return { ok: true, json: () => Promise.resolve(body) } as unknown as Response;
}

function shot(profileName: string): ShotRow {
  return { id: 1, machineId: 2, timestamp: 1000, duration: 250, profileName };
}

describe('GaggiMate phase lookup (#2650)', () => {
  beforeEach(() => {
    fetchSpy.mockReset();
    S.machineProfiles = [];
    S.activeMachineId = null;
  });

  it('uses the string id of the loaded list for the active machine', async () => {
    S.activeMachineId = 2;
    S.machineProfiles = [{ name: 'Profile One', id: 'abc123' }];
    fetchSpy.mockResolvedValue(jsonResponse(phasesBody));

    const result = await _loadGmPhases(shot('Profile One'), 0);

    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(String(fetchSpy.mock.calls[0]?.[0])).toContain('api/machine/profile/abc123?machineId=2');
    expect(result?.map(p => p.phaseType)).toEqual(['preinfusion', 'brew']);
  });

  it('gives the same phases with all machines selected', async () => {
    S.activeMachineId = null;
    fetchSpy.mockImplementation((url: string) => {
      if (url.includes('api/machine/profiles')) {
        return Promise.resolve(jsonResponse({ optionsRaw: [{ name: 'Profile Two', id: 'abc123' }] }));
      }
      return Promise.resolve(jsonResponse(phasesBody));
    });

    const result = await _loadGmPhases(shot('Profile Two'), 0);

    expect(fetchSpy.mock.calls.map(c => String(c[0]))).toEqual([
      'api/machine/profiles?machineId=2',
      'api/machine/profile/abc123?machineId=2',
    ]);
    expect(result).toEqual([
      { name: 'Preinfusion', phaseType: 'preinfusion', t0: 0, t1: 5 },
      { name: 'Brew', phaseType: 'brew', t0: 5, t1: 30 },
    ]);
  });

  it('sends no request for a matched profile without an id', async () => {
    S.activeMachineId = 2;
    S.machineProfiles = [{ name: 'Profile Three' }];

    const result = await _loadGmPhases(shot('Profile Three'), 0);

    expect(fetchSpy).not.toHaveBeenCalled();
    expect(result).toBeNull();
  });
});
