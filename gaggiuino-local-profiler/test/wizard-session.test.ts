import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

const h = vi.hoisted(() => ({ watch: vi.fn() }));
vi.mock('../public-src/sse.js', () => ({ setWatchedMachine: h.watch }));

// wizard-session.ts imports state/index.ts (which reads localStorage and
// navigator at module load) and live-sync.ts, so stub the minimum browser
// globals to import the module graph under vitest's node environment (same
// pattern as test/profile-dialin-wizard.test.ts).
const g = globalThis as unknown as Record<string, unknown>;

const store = new Map<string, string>();
const localStorageStub = {
  getItem: (key: string): string | null => store.get(key) ?? null,
  setItem: (key: string, value: string): void => { store.set(key, value); },
  removeItem: (key: string): void => { store.delete(key); },
};
g.localStorage = localStorageStub;
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { checkForCandidate, createWizardSession, newestShotIdsByMachine, renderChips, scoreBadgeClass, startAwaitingShot } = await import('../public-src/views/wizard-session.js');
const { esc } = await import('../public-src/utils.js');

interface TestSession extends Record<string, unknown> {
  status: string;
}

const setItemSpy = vi.spyOn(localStorageStub, 'setItem');
const removeItemSpy = vi.spyOn(localStorageStub, 'removeItem');

// Minimal document whose only field the wizard plumbing reads is the override
// input (plus activeElement for textEntryFocused()).
function fakeDocument(overrideValue: string | null) {
  const input = overrideValue === null ? null : { value: overrideValue };
  return {
    activeElement: null,
    getElementById: (id: string) => (id === 'dwOverrideInput' ? input : null),
  };
}

function makeWizard(onTick: () => void) {
  return createWizardSession<TestSession, unknown>({
    stateKey: 'dialinSession',
    storageKey: 'glp_dialin_session',
    overrideInputId: 'dwOverrideInput',
    machineId: () => null,
    onTick,
  });
}

describe('createWizardSession (#1622 shared wizard plumbing)', () => {
  beforeEach(() => {
    store.clear();
    setItemSpy.mockClear();
    removeItemSpy.mockClear();
    S.dialinSession = null;
    g.document = fakeDocument(null);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('mirrors the session to its own localStorage key, and removes it when cleared', () => {
    const wizard = makeWizard(() => {});
    S.dialinSession = { status: 'active' };
    wizard.persist();
    expect(setItemSpy).toHaveBeenCalledWith('glp_dialin_session', JSON.stringify({ status: 'active' }));

    S.dialinSession = null;
    wizard.persist();
    expect(removeItemSpy).toHaveBeenCalledWith('glp_dialin_session');
  });

  it('startPoll replaces any running timer, stopPoll clears it', () => {
    vi.useFakeTimers();
    const onTick = vi.fn();
    const wizard = makeWizard(onTick);
    S.dialinSession = { status: 'active' };

    wizard.startPoll();
    wizard.startPoll();
    vi.advanceTimersByTime(3000);
    expect(onTick).toHaveBeenCalledTimes(1);

    wizard.stopPoll();
    vi.advanceTimersByTime(3000);
    expect(onTick).toHaveBeenCalledTimes(1);
  });

  // #2673: only a watched machine is polled, unless it is the default one.
  it('watches a second machine while it waits, and no machine for the default one', () => {
    vi.useFakeTimers();
    S.machines = [{ id: 1, isDefault: true }, { id: 3, isDefault: false }];
    const watchedFor = (id: number | null): unknown => {
      h.watch.mockClear();
      const wizard = createWizardSession({ stateKey: 'dialinSession', storageKey: 'k', overrideInputId: 'dwOverrideInput', machineId: () => id, onTick: () => {} });
      wizard.startPoll();
      const watched: unknown = h.watch.mock.lastCall?.[0];
      wizard.stopPoll();
      expect(h.watch).toHaveBeenLastCalledWith(null);
      return watched;
    };
    expect(watchedFor(3)).toBe(3);
    expect(watchedFor(1)).toBeNull();
    expect(watchedFor(null)).toBeNull();
    S.machines = [];
  });

  it('holds the poll back while a manual override value is present', () => {
    vi.useFakeTimers();
    const onTick = vi.fn();
    const wizard = makeWizard(onTick);
    S.dialinSession = { status: 'active' };
    g.document = fakeDocument('7');

    expect(wizard.overrideHasValue()).toBe(true);
    wizard.startPoll();
    vi.advanceTimersByTime(3000);
    expect(onTick).not.toHaveBeenCalled();

    wizard.stopPoll();
  });

  // #1615: with storage blocked by the browser even reading the global
  // throws; persisting must degrade to "not remembered", not crash the wizard.
  it('persist() does not throw when the browser blocks storage', () => {
    const wizard = makeWizard(() => {});
    Object.defineProperty(g, 'localStorage', {
      get() { throw new DOMException('The operation is insecure.', 'SecurityError'); },
      configurable: true,
    });
    try {
      S.dialinSession = { status: 'active' };
      expect(() => wizard.persist()).not.toThrow();
      S.dialinSession = null;
      expect(() => wizard.persist()).not.toThrow();
    } finally {
      Object.defineProperty(g, 'localStorage', { value: localStorageStub, configurable: true, writable: true });
    }
  });
});

describe('score badges (#2094)', () => {
  it('maps a score onto the shared score-scale badge', () => {
    expect(scoreBadgeClass(92)).toBe('badge badge--score-great');
    expect(scoreBadgeClass(80)).toBe('badge badge--score-good');
    expect(scoreBadgeClass(50)).toBe('badge badge--score-low');
    expect(scoreBadgeClass(null)).toBe('badge');
  });

  it('renders every round as a badge without an inline colour', () => {
    const rounds: { score: number | null }[] = [{ score: 80 }, { score: null }];
    const out = renderChips(rounds, r => esc(r.score ?? 'none'));
    expect(out).toContain('<div class="badge badge--score-good">');
    expect(out).toContain('<div class="badge">');
    expect(out).not.toContain('style=');
    expect(out).not.toContain('dw-chip"');
  });
});

describe('new shot detection by id (#2483)', () => {
  function waitingSession(): { awaitingShotSince: number | null; awaitingAfterIds?: Record<string, number> | null; dismissedShotIds: number[]; rounds: { shotId: number }[]; candidateShotId: number | null } {
    return { awaitingShotSince: null, dismissedShotIds: [], rounds: [], candidateShotId: null };
  }

  afterEach(() => { S.allShots = []; S.allShotsLoaded = false; });

  it('picks up the new shot when the machine clock is 5 minutes behind', () => {
    const now = Math.floor(Date.now() / 1000);
    S.allShots = [{ id: 41, machineId: 1, timestamp: now - 3600 }];
    const s = waitingSession();
    startAwaitingShot(s);
    checkForCandidate(s, [{ id: 41, machineId: 1, timestamp: now - 3600 }, { id: 42, machineId: 1, timestamp: now - 300 }]);
    expect(s.candidateShotId).toBe(42);
  });

  it("ignores shots at or below the machine's id mark", () => {
    const s = waitingSession();
    s.awaitingShotSince = 1000;
    s.awaitingAfterIds = { '1': 41 };
    checkForCandidate(s, [{ id: 41, machineId: 1, timestamp: Math.floor(Date.now() / 1000) + 600 }]);
    expect(s.candidateShotId).toBeNull();
  });

  it("keeps each machine's id mark apart", () => {
    const s = waitingSession();
    s.awaitingShotSince = 1000;
    s.awaitingAfterIds = { '1': 41, '2': 20000005 };
    checkForCandidate(s, [{ id: 20000005, machineId: 2 }, { id: 42 }]);
    expect(s.candidateShotId).toBe(42);
    s.candidateShotId = null;
    checkForCandidate(s, [{ id: 20000005, machineId: 2 }, { id: 41, machineId: 1 }]);
    expect(s.candidateShotId).toBeNull();
  });

  it('skips trashed, dismissed and already recorded shots and picks the newest id', () => {
    const s = waitingSession();
    s.awaitingShotSince = 1000;
    s.awaitingAfterIds = { '1': 10 };
    s.rounds = [{ shotId: 11 }];
    s.dismissedShotIds = [12];
    checkForCandidate(s, [
      { id: 11 }, { id: 12 }, { id: 13, _trashed: true }, { id: 14 }, { id: 15 },
    ]);
    expect(s.candidateShotId).toBe(15);
  });

  it('keeps the timestamp rule for a session saved before #2483', () => {
    const s = waitingSession();
    s.awaitingShotSince = 1000;
    checkForCandidate(s, [{ id: 5, timestamp: 999 }]);
    expect(s.candidateShotId).toBeNull();
    checkForCandidate(s, [{ id: 6, timestamp: 1000 }]);
    expect(s.candidateShotId).toBe(6);
  });

  it('records the highest shot id per machine', () => {
    expect(newestShotIdsByMachine([{ id: 3 }, { id: 5, machineId: 1 }, { id: 20000002, machineId: 2 }, { id: 20000001, machineId: 2 }]))
      .toEqual({ '1': 5, '2': 20000002 });
  });

  it('ignores demo shots when a real machine-1 shot arrives', () => {
    S.allShotsLoaded = true;
    const now = Math.floor(Date.now() / 1000);
    // Demo seed, stored under machine 1 (the machine_id default).
    S.allShots = [{ id: 900_000_001, machineId: 1, timestamp: now - 60 }];
    const s = waitingSession();
    startAwaitingShot(s);
    // A real machine connected afterwards imports shots with small ids.
    checkForCandidate(s, [
      { id: 900_000_001, machineId: 1, timestamp: now - 60 },
      { id: 7, machineId: 1, timestamp: now - 300 },
    ]);
    expect(s.candidateShotId).toBe(7);
  });

  it('does not let demo shots push a machine id mark into the demo band', () => {
    expect(newestShotIdsByMachine([{ id: 900_000_001 }, { id: 5 }])).toEqual({ '1': 5 });
    expect(newestShotIdsByMachine([{ id: 900_000_001 }, { id: 900_000_002 }])).toEqual({});
  });

  it('never offers a demo shot as the candidate', () => {
    const s = waitingSession();
    s.awaitingShotSince = 1000;
    s.awaitingAfterIds = { '1': 5 };
    checkForCandidate(s, [{ id: 900_000_002, machineId: 1 }]);
    expect(s.candidateShotId).toBeNull();
  });

  // #2538: the shot list fills in the background; a machine with no loaded
  // shot has no mark, so its history must not count as new once it arrives.
  it('does not offer old shots of a machine whose shots load later', () => {
    S.allShotsLoaded = false;
    const now = Math.floor(Date.now() / 1000);
    S.allShots = [{ id: 41, machineId: 1, timestamp: now - 3600 }];
    const s = waitingSession();
    startAwaitingShot(s);
    checkForCandidate(s, [
      { id: 41, machineId: 1, timestamp: now - 3600 },
      { id: 20000005, machineId: 2, timestamp: now - 86400 },
    ]);
    expect(s.candidateShotId).toBeNull();
    checkForCandidate(s, [
      { id: 41, machineId: 1, timestamp: now - 3600 },
      { id: 20000005, machineId: 2, timestamp: now - 86400 },
      { id: 20000006, machineId: 2, timestamp: now + 5 },
    ]);
    expect(s.candidateShotId).toBe(20000006);
  });

  it('finds the first shot of a machine without shots when its clock is behind', () => {
    S.allShotsLoaded = true;
    S.allShots = [];
    const now = Math.floor(Date.now() / 1000);
    const s = waitingSession();
    startAwaitingShot(s);
    checkForCandidate(s, [{ id: 1, machineId: 1, timestamp: now - 300 }]);
    expect(s.candidateShotId).toBe(1);
  });

  it('does nothing while not waiting', () => {
    const s = waitingSession();
    checkForCandidate(s, [{ id: 99 }, { id: 100, machineId: 2 }]);
    expect(s.candidateShotId).toBeNull();
  });
});
