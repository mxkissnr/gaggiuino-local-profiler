import { describe, it, expect, vi, beforeEach } from 'vitest';

// machines-settings.ts's restoreActiveMachine() IIFE reads localStorage at
// *module import time* — set a persisted activeMachineId before the first
// import below, to simulate the returning-user case (#526) where
// S.activeMachineId is already set from a previous session, not left at
// its null default the way a brand-new session (or the screenshots.mjs
// browser context) would leave it.
// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis so the minimal fakes below need not satisfy the full
// Storage/Navigator/Window shapes.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= {
  getItem: (key: string): string | null => (key === 'glp_active_machine' ? '1' : null),
  setItem: () => {},
};
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

// initAnalytics is called on window (which is globalThis here); a typed bridge
// keeps the mock's assertions lint-safe.
const win = globalThis as unknown as { initAnalytics: ReturnType<typeof vi.fn> };

const { S } = await import('../public-src/state/index.js');
const { loadMachines, resolveActiveMachineId } = await import('../public-src/components/machines-settings.js');

// Generic permissive fetch stub — loadMachines()'s own applyActiveMachineChange()
// call fires a few unrelated, unawaited follow-up fetches (profile list,
// status poll); none of them matter to this test, they just need to resolve
// cleanly instead of rejecting into an unhandled promise.
interface MachineFixture { id: number; name: string; isDefault: boolean }
function stubFetch(machines: MachineFixture[]): void {
  g.fetch = (url: string) => {
    if (String(url).includes('api/machines')) return Promise.resolve({ ok: true, json: () => Promise.resolve(machines) });
    return Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
  };
}

describe('loadMachines (#526 render race)', () => {
  beforeEach(() => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    S.activeMachineId = 1; // persisted from the previous session, as restoreActiveMachine() set it
    S.allShots = [];
    win.initAnalytics = vi.fn();
  });

  it('refreshes the Analytics view once >=2 machines finish loading, even though activeMachineId was already set (returning-user session)', async () => {
    S.currentMode = 'analytics'; // user already switched to Analytics before this fetch resolved
    stubFetch([
      { id: 1, name: 'Gaggiuino', isDefault: true },
      { id: 2, name: 'GaggiMate Sim', isDefault: false },
    ]);

    await loadMachines();

    expect(S.machines).toHaveLength(2);
    expect(win.initAnalytics).toHaveBeenCalledTimes(1);
  });

  it('does not touch Analytics when the user is on a different view', async () => {
    S.currentMode = 'shots';
    stubFetch([
      { id: 1, name: 'Gaggiuino', isDefault: true },
      { id: 2, name: 'GaggiMate Sim', isDefault: false },
    ]);

    await loadMachines();

    expect(win.initAnalytics).not.toHaveBeenCalled();
  });

  // #1323: a remembered machine that no longer exists (deleted, or pulled in
  // from another device through the shared ui_prefs) used to keep filtering
  // the shot history to nothing. It must fall back to "all".
  it('falls back to "all" when the remembered machine id is not in the loaded list', async () => {
    S.currentMode = 'shots';
    S.activeMachineId = 99; // stale id: no machine with this id exists any more
    stubFetch([{ id: 1, name: 'Gaggiuino', isDefault: true }]);

    await loadMachines();

    expect(S.activeMachineId).toBe('all');
  });
});

// The single validation both loadMachines() and main.ts's start-up ui-prefs
// callback use, so a server-supplied id cannot bypass it (#1323, review finding 1).
describe('resolveActiveMachineId (#1323)', () => {
  beforeEach(() => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    S.activeMachineId = 'all';
    S.allShots = [];
    win.initAnalytics = vi.fn();
  });

  it('keeps a numeric id that is present in the loaded list', async () => {
    stubFetch([
      { id: 1, name: 'Gaggiuino', isDefault: true },
      { id: 2, name: 'GaggiMate Sim', isDefault: false },
    ]);

    await loadMachines();

    expect(resolveActiveMachineId(2)).toBe(2);
  });

  it('falls back to "all" for a numeric id that is missing from the loaded list', async () => {
    stubFetch([{ id: 1, name: 'Gaggiuino', isDefault: true }]);

    await loadMachines();

    expect(resolveActiveMachineId(99)).toBe('all');
  });

  it('leaves a numeric id alone while the list has not loaded yet, for loadMachines() to validate later', async () => {
    stubFetch([]);

    await loadMachines();

    expect(S.machines).toHaveLength(0);
    expect(resolveActiveMachineId(99)).toBe(99);
  });

  it("keeps 'all'", async () => {
    stubFetch([{ id: 1, name: 'Gaggiuino', isDefault: true }]);

    await loadMachines();

    expect(resolveActiveMachineId('all')).toBe('all');
  });
});

// #2284: page load calls loadMachines() from several places at once (the boot
// task and the settings/live-sync paths). Concurrent calls must share one
// request; a call after it finished must fetch again.
describe('loadMachines in-flight join (#2284)', () => {
  beforeEach(() => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    S.activeMachineId = 1;
    S.allShots = [];
    win.initAnalytics = vi.fn();
  });

  it('joins concurrent calls and loads again after they finished', async () => {
    let resolveMachines!: (value: MachineFixture[]) => void;
    const pending = new Promise<MachineFixture[]>(res => { resolveMachines = res; });
    let machineCalls = 0;
    const fetchSpy = vi.fn((url: string) => {
      if (String(url) === 'api/machines') {
        machineCalls += 1;
        return pending.then(machines => ({ ok: true, json: () => Promise.resolve(machines) }));
      }
      return Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
    });
    g.fetch = fetchSpy;

    const first = loadMachines();
    const second = loadMachines();
    // The second caller joins the first load instead of starting another.
    expect(second).toBe(first);
    resolveMachines([{ id: 1, name: 'Gaggiuino', isDefault: true }]);
    await Promise.all([first, second]);
    expect(machineCalls).toBe(1);

    // A call after the joined request settled loads again.
    await loadMachines();
    expect(machineCalls).toBe(2);
  });
});
