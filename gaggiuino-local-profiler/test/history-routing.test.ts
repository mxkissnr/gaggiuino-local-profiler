import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import type { ShotMeta } from '../public-src/state/index.js';

// #2275: hash routes for the main views and the shot, Back closes the open
// sheet or dialog first, then returns to the previous view, and a reload keeps
// the view. An in-memory history stands in for the browser's: pushState drops
// the forward entries, back() moves one entry down and fires popstate (or
// "leaves the app" on the first entry).

interface Entry { state: unknown; hash: string }

class FakeHistory {
  entries: Entry[];
  index = 0;
  left = false;
  popListeners: Array<() => void> = [];
  navListeners: Array<(e: { navigationType: string }) => void> = [];
  constructor(first: Entry) { this.entries = [first]; }
  get state(): unknown { return this.entries[this.index]?.state ?? null; }
  get hash(): string { return this.entries[this.index]?.hash ?? ''; }
  pushState(state: unknown, _title: string, url: string): void {
    this.entries.splice(this.index + 1);
    this.entries.push({ state, hash: url });
    this.index = this.entries.length - 1;
  }
  replaceState(state: unknown, _title: string, url: string): void {
    this.entries[this.index] = { state, hash: url };
  }
  back(): void {
    if (this.index === 0) { this.left = true; return; }
    this.index -= 1;
    for (const listener of this.navListeners) listener({ navigationType: 'traverse' });
    for (const listener of this.popListeners) listener();
  }
  // A followed link or a typed address.
  follow(hash: string): void {
    this.pushState(null, '', hash);
    for (const listener of this.navListeners) listener({ navigationType: 'push' });
    for (const listener of this.popListeners) listener();
  }
}

const g = globalThis as unknown as Record<string, unknown>;

function memoryStorage(): Storage {
  const store = new Map<string, string>();
  return {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => { store.set(k, v); },
    removeItem: (k: string) => { store.delete(k); },
  } as unknown as Storage;
}

beforeEach(() => {
  g.localStorage = memoryStorage();
  g.sessionStorage = memoryStorage();
});

// Fresh modules per test (the router keeps module state), a fake history
// whose first entry carries `hash`/`state`, and window.switchMode/selectShot
// stand-ins that, like the real ones, end in syncRoute().
async function boot(hash = '', state: unknown = null) {
  vi.resetModules();
  const h = new FakeHistory({ state, hash });
  g.history = h;
  g.location = { get hash(): string { return h.hash; } };
  // The real toast needs a document; the route's notice is checked by call.
  const showToast = vi.fn();
  vi.doMock('../public-src/components/toast.js', () => ({ showToast }));
  const { S } = await import('../public-src/state/index.js');
  const route = await import('../public-src/components/route.js');
  S.currentMode = 'shots';
  S.shots = [{ id: 41 }, { id: 42 }] as unknown as ShotMeta[];
  S.primaryShotId = 41;
  S.ordersFeature = false;
  const switchMode = vi.fn((mode: string) => { S.currentMode = mode; route.syncRoute(); });
  const selectShot = vi.fn((id: number) => { S.primaryShotId = id; S.compareShotId = null; route.syncRoute(); });
  g.window = {
    addEventListener: (type: string, fn: () => void) => { if (type === 'popstate') h.popListeners.push(fn); },
    switchMode,
    selectShot,
    navigation: { addEventListener: (_type: string, fn: (e: { navigationType: string }) => void) => { h.navListeners.push(fn); } },
  };
  const showCompare = vi.fn((id: number | null) => { S.compareShotId = id; route.syncRoute(); });
  return { h, S, route, switchMode, selectShot, showCompare, showToast };
}

describe('route parsing (#2275)', () => {
  it('parses view and shot routes', async () => {
    const { route } = await boot();
    expect(route.parseRoute('#/analytics')).toEqual({ mode: 'analytics', shotId: null, compareId: null });
    expect(route.parseRoute('#/shots/42')).toEqual({ mode: 'shots', shotId: 42, compareId: null });
  });

  it('parses a comparison route', async () => {
    const { route } = await boot();
    expect(route.parseRoute('#/shots/42/compare/41')).toEqual({ mode: 'shots', shotId: 42, compareId: 41 });
  });

  it('rejects malformed comparison routes', async () => {
    const { route } = await boot();
    for (const hash of [
      '#/shots/42/compare/42', '#/shots/compare/41', '#/analytics/5/compare/4',
      '#/shots/42/compare/0', '#/shots/42/compare/', '#/shots/42/compare/abc',
      '#/shots/42/vs/41', '#/analytics/compare/4',
    ]) {
      expect(route.parseRoute(hash)).toBeNull();
    }
  });

  it('builds the comparison address', async () => {
    const { route } = await boot();
    expect(route.routeHash('shots', 42, 41)).toBe('#/shots/42/compare/41');
    expect(route.routeHash('analytics', 42, 41)).toBe('#/analytics');
    expect(route.routeHash('shots', null, 41)).toBe('#/shots');
  });

  it('rejects unknown, malformed and foreign hashes', async () => {
    const { route } = await boot();
    for (const hash of ['', '#', '#key=abc', '#/nope', '#/shots/abc', '#/analytics/5', '#/shots/0', '/shots']) {
      expect(route.parseRoute(hash)).toBeNull();
    }
  });

  it('builds hash-only addresses', async () => {
    const { route } = await boot();
    expect(route.routeHash('shots', 42)).toBe('#/shots/42');
    expect(route.routeHash('analytics', 42)).toBe('#/analytics');
    expect(route.routeHash('shots', null)).toBe('#/shots');
  });
});

describe('first paint of a routed page (#2623)', () => {
  afterEach(() => { delete g.document; });

  it('marks a route to another view until routing starts, and leaves Shots alone', async () => {
    for (const [hash, marked] of [['#/analytics', true], ['#/shots/42', false], ['', false]] as const) {
      const classes = new Set<string>();
      g.document = { body: { classList: { add: (c: string) => classes.add(c), remove: (c: string) => classes.delete(c) } } };
      const { route } = await boot(hash);
      route.markPendingRoute();
      expect(classes.has('route-pending')).toBe(marked);
      route.startRouting(() => false);
      expect(classes.has('route-pending')).toBe(false);
    }
  });
});

describe('routing start and address sync (#2275)', () => {
  it('does nothing before routing starts', async () => {
    const { h, route } = await boot();
    route.syncRoute();
    expect(h.entries).toEqual([{ state: null, hash: '' }]);
  });

  it('opens the hashed view in the page entry and pushes no entry at start', async () => {
    const { h, route, switchMode } = await boot('#/analytics');
    route.startRouting(() => false);
    expect(switchMode).toHaveBeenCalledWith('analytics');
    expect(h.entries).toEqual([{ state: null, hash: '#/analytics' }]);
    expect(h.index).toBe(0);
  });

  it('writes the route into the page entry on a fresh load without a hash', async () => {
    const { h, route } = await boot('');
    route.startRouting(() => false);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/41' }]);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/41');
  });

  it('fills in the shot once the shot list settles after routing started', async () => {
    const { h, S, route } = await boot('');
    S.primaryShotId = null;
    route.startRouting(() => false);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots' }]);
    S.primaryShotId = 42;
    route.syncRoute();
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/42' }]);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/42');
  });

  it('keeps the history on a reload', async () => {
    const { h, route, switchMode } = await boot('#/library', { other: true });
    route.startRouting(() => false);
    expect(switchMode).toHaveBeenCalledWith('library');
    expect(h.entries).toEqual([{ state: { other: true }, hash: '#/library' }]);
  });

  it('restores the last route of the tab when the address has none', async () => {
    (g.sessionStorage as Storage).setItem('glp_route', '#/maintenance');
    const { h, route, switchMode } = await boot('');
    route.startRouting(() => false);
    expect(switchMode).toHaveBeenCalledWith('maintenance');
    expect(h.hash).toBe('#/maintenance');
  });

  it('opens the shot a route names', async () => {
    const { h, route, selectShot } = await boot('#/shots/42');
    route.startRouting(() => false);
    expect(selectShot).toHaveBeenCalledWith(42);
    expect(h.hash).toBe('#/shots/42');
  });

  it('ignores the orders route while orders are off', async () => {
    const { h, route, switchMode } = await boot('#/orders');
    route.startRouting(() => false);
    expect(switchMode).not.toHaveBeenCalled();
    expect(h.hash).toBe('#/shots/41');
  });

  it('pushes an entry for another view and replaces it for another shot', async () => {
    const { h, S, route } = await boot();
    route.startRouting(() => false);
    S.currentMode = 'analytics';
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/41', '#/analytics']);
    S.currentMode = 'shots';
    route.syncRoute();
    S.primaryShotId = 42;
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/41', '#/analytics', '#/shots/42']);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/42');
  });
});

describe('routed shot outside the machine filter (#2408)', () => {
  // Machine 1 is selected and shows shots 41 and 42; shot 7 belongs to
  // machine 2. The stand-in for the topbar switch re-filters like the real
  // one (applyActiveMachineChange).
  function twoMachines(S: { allShots: ShotMeta[]; allShotsLoaded: boolean }, loaded: boolean, withShot7 = true): void {
    S.allShots = [
      ...(withShot7 ? [{ id: 7, machineId: 2 }] : []),
      { id: 41, machineId: 1 },
      { id: 42, machineId: 1 },
    ] as unknown as ShotMeta[];
    S.allShotsLoaded = loaded;
  }

  // The topbar switch the boot step injects; the real one re-filters S.shots
  // through applyActiveMachineChange() as well.
  function machineSwitch(S: { allShots: ShotMeta[]; shots: ShotMeta[] }) {
    return vi.fn((id: number) => { S.shots = S.allShots.filter(s => (s.machineId ?? 1) === id); });
  }

  it('opens a shot of another machine with that machine selected', async () => {
    const { h, S, route, selectShot, showToast } = await boot('#/shots/7');
    twoMachines(S, true);
    const showMachine = machineSwitch(S);
    route.startRouting(() => false, showMachine);
    expect(showMachine).toHaveBeenCalledWith(2);
    expect(S.shots.map(s => s.id)).toEqual([7]);
    expect(selectShot).toHaveBeenCalledWith(7);
    expect(S.primaryShotId).toBe(7);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/7' }]);
    expect(showToast).not.toHaveBeenCalled();
  });

  it('shows a notice for an unknown shot and keeps its address', async () => {
    const { h, S, route, selectShot, showToast } = await boot('#/shots/99');
    twoMachines(S, true);
    const { t } = await import('../public-src/i18n.js');
    route.startRouting(() => false);
    expect(selectShot).not.toHaveBeenCalled();
    expect(showToast).toHaveBeenCalledTimes(1);
    expect(showToast).toHaveBeenCalledWith(t('route_shot_missing'));
    expect(S.primaryShotId).toBe(41);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/99' }]);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/99');
    // A later sidebar render must not rewrite it to the shot on screen.
    route.syncRoute();
    expect(h.hash).toBe('#/shots/99');
  });

  it('releases the address once another shot is opened', async () => {
    const { h, S, route } = await boot('#/shots/99');
    twoMachines(S, true);
    route.startRouting(() => false);
    S.primaryShotId = 42;
    route.syncRoute();
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/42' }]);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/42');
  });

  it('waits for the rest of the shot list before it decides', async () => {
    const { h, S, route, selectShot, showToast } = await boot('#/shots/7');
    twoMachines(S, false, false);
    const showMachine = machineSwitch(S);
    route.startRouting(() => false, showMachine);
    expect(selectShot).not.toHaveBeenCalled();
    expect(showToast).not.toHaveBeenCalled();
    expect(h.hash).toBe('#/shots/7');
    route.syncRoute();
    expect(h.hash).toBe('#/shots/7');
    twoMachines(S, true);
    route.resolveHeldRoute();
    expect(showMachine).toHaveBeenCalledWith(2);
    expect(selectShot).toHaveBeenCalledWith(7);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/7' }]);
    expect(showToast).not.toHaveBeenCalled();
  });

  it('shows the notice once when the full shot list lacks the shot', async () => {
    const { h, S, route, showToast } = await boot('#/shots/99');
    twoMachines(S, false);
    route.startRouting(() => false);
    expect(showToast).not.toHaveBeenCalled();
    S.allShotsLoaded = true;
    route.resolveHeldRoute();
    route.resolveHeldRoute();
    expect(showToast).toHaveBeenCalledTimes(1);
    expect(h.hash).toBe('#/shots/99');
  });

  it('pushes an entry when a comparison starts and Back returns to shot A', async () => {
    const { h, S, route, showCompare } = await boot();
    route.startRouting(() => false, undefined, showCompare);
    S.compareShotId = 42;
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/41', '#/shots/41/compare/42']);
    expect(h.index).toBe(1);
    h.back();
    expect(showCompare).toHaveBeenCalledWith(null);
    expect(S.compareShotId).toBeNull();
    expect(h.hash).toBe('#/shots/41');
    expect(h.index).toBe(0);
  });

  it('replaces the entry when shot B changes', async () => {
    const { h, S, route, showCompare } = await boot();
    S.shots = [{ id: 41 }, { id: 42 }, { id: 43 }] as unknown as ShotMeta[];
    route.startRouting(() => false, undefined, showCompare);
    S.compareShotId = 42;
    route.syncRoute();
    S.compareShotId = 43;
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/41', '#/shots/41/compare/43']);
  });

  it('steps back over its own entry when the user ends a comparison', async () => {
    const closer = vi.fn(() => true);
    const { h, S, route, showCompare } = await boot();
    route.startRouting(closer, undefined, showCompare);
    S.compareShotId = 42;
    route.syncRoute();
    S.compareShotId = null;
    route.syncRoute();
    expect(h.index).toBe(0);
    expect(h.hash).toBe('#/shots/41');
    expect(closer).not.toHaveBeenCalled();
    h.back();
    expect(h.left).toBe(true);
  });

  it('replaces the entry when a new shot opens during a comparison', async () => {
    const { h, S, route, showCompare } = await boot();
    S.shots = [{ id: 41 }, { id: 42 }, { id: 43 }] as unknown as ShotMeta[];
    route.startRouting(() => false, undefined, showCompare);
    S.compareShotId = 42;
    route.syncRoute();
    S.primaryShotId = 43;
    S.compareShotId = null;
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/41', '#/shots/43']);
    expect(h.index).toBe(1);
    expect(h.left).toBe(false);
  });

  it('rewrites the entry when a loaded comparison ends', async () => {
    const { h, S, route, showCompare } = await boot('#/shots/41/compare/42');
    route.startRouting(() => false, undefined, showCompare);
    expect(showCompare).toHaveBeenCalledWith(42);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/41/compare/42' }]);
    S.compareShotId = null;
    route.syncRoute();
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/41' }]);
    expect(h.left).toBe(false);
  });

  it('restores a comparison from the address without adding an entry', async () => {
    const { h, S, route, selectShot, showCompare } = await boot('#/shots/42/compare/41');
    route.startRouting(() => false, undefined, showCompare);
    expect(selectShot).toHaveBeenCalledWith(42);
    expect(showCompare).toHaveBeenCalledWith(41);
    expect(S.compareShotId).toBe(41);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/42/compare/41' }]);
    expect((g.sessionStorage as Storage).getItem('glp_route')).toBe('#/shots/42/compare/41');
  });

  it('restores a comparison from the tab session after a Home Assistant reload', async () => {
    (g.sessionStorage as Storage).setItem('glp_route', '#/shots/41/compare/42');
    const { h, route, showCompare } = await boot('');
    route.startRouting(() => false, undefined, showCompare);
    expect(showCompare).toHaveBeenCalledWith(42);
    expect(h.hash).toBe('#/shots/41/compare/42');
  });

  it('lets the address end a stored comparison', async () => {
    const { h, S, route, showCompare } = await boot('#/shots/41');
    S.compareShotId = 42;
    route.startRouting(() => false, undefined, showCompare);
    expect(showCompare).toHaveBeenCalledWith(null);
    expect(S.compareShotId).toBeNull();
    expect(h.hash).toBe('#/shots/41');
  });

  it('writes a stored comparison into the page entry when the address names none', async () => {
    const { h, S, route, showCompare } = await boot('');
    S.compareShotId = 42;
    route.startRouting(() => false, undefined, showCompare);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/41/compare/42' }]);
  });

  it('leaves a comparison the list does not show out of the address', async () => {
    const { h, S, route, showCompare } = await boot('');
    route.startRouting(() => false, undefined, showCompare);
    S.compareShotId = 99;
    route.syncRoute();
    expect(h.hash).toBe('#/shots/41');
  });

  it('leaves a comparison with the open shot itself out of the address', async () => {
    // Trashing shot A can move the open shot onto shot B while B stays the
    // comparison (adjacent shots); #/shots/B/compare/B is not a valid route.
    const { h, S, route, showCompare } = await boot('#/shots/42');
    route.startRouting(() => false, undefined, showCompare);
    S.primaryShotId = 42;
    S.compareShotId = 42;
    route.syncRoute();
    expect(h.hash).toBe('#/shots/42');
    expect(route.parseRoute(h.hash)).toEqual({ mode: 'shots', shotId: 42, compareId: null });
    S.currentMode = 'analytics';
    route.syncRoute();
    expect(h.entries.map(e => e.hash)).toEqual(['#/shots/42', '#/analytics']);
    expect(h.index).toBe(1);
  });

  it('waits for shot B on a later page', async () => {
    const { h, S, route, showCompare, showToast } = await boot('#/shots/41/compare/7');
    twoMachines(S, false, false);
    route.startRouting(() => false, undefined, showCompare);
    expect(showCompare).not.toHaveBeenCalled();
    expect(h.hash).toBe('#/shots/41/compare/7');
    route.syncRoute();
    expect(h.hash).toBe('#/shots/41/compare/7');
    S.allShots = [{ id: 7, machineId: 1 }, { id: 41, machineId: 1 }, { id: 42, machineId: 1 }] as unknown as ShotMeta[];
    S.shots = S.allShots;
    S.allShotsLoaded = true;
    route.resolveHeldRoute();
    expect(showCompare).toHaveBeenCalledWith(7);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/41/compare/7' }]);
    expect(showToast).not.toHaveBeenCalled();
  });

  it('opens shot A alone with a notice when shot B is missing', async () => {
    const { h, S, route, showCompare, showToast } = await boot('#/shots/41/compare/99');
    const { t } = await import('../public-src/i18n.js');
    twoMachines(S, true);
    route.startRouting(() => false, undefined, showCompare);
    expect(showToast).toHaveBeenCalledTimes(1);
    expect(showToast).toHaveBeenCalledWith(t('route_shot_missing'));
    expect(showCompare).not.toHaveBeenCalled();
    expect(h.hash).toBe('#/shots/41');
  });

  it('opens shot A alone when shot B belongs to another machine', async () => {
    const { h, S, route, showCompare, showToast } = await boot('#/shots/41/compare/7');
    twoMachines(S, true);
    const showMachine = machineSwitch(S);
    route.startRouting(() => false, showMachine, showCompare);
    expect(showMachine).not.toHaveBeenCalled();
    expect(showCompare).not.toHaveBeenCalled();
    expect(showToast).not.toHaveBeenCalled();
    expect(h.hash).toBe('#/shots/41');
  });

  it('keeps shot B with a held shot A until the list is in', async () => {
    const { h, S, route, selectShot, showCompare, showToast } = await boot('#/shots/7/compare/8');
    twoMachines(S, false, false);
    const showMachine = machineSwitch(S);
    route.startRouting(() => false, showMachine, showCompare);
    expect(h.hash).toBe('#/shots/7/compare/8');
    S.allShots = [
      { id: 7, machineId: 2 }, { id: 8, machineId: 2 },
      { id: 41, machineId: 1 }, { id: 42, machineId: 1 },
    ] as unknown as ShotMeta[];
    S.allShotsLoaded = true;
    route.resolveHeldRoute();
    expect(showMachine).toHaveBeenCalledWith(2);
    expect(selectShot).toHaveBeenCalledWith(7);
    expect(showCompare).toHaveBeenCalledWith(8);
    expect(S.compareShotId).toBe(8);
    expect(h.entries).toEqual([{ state: null, hash: '#/shots/7/compare/8' }]);
    expect(showToast).not.toHaveBeenCalled();
  });
});

describe('a link over an open sheet (#2617)', () => {
  it('closes the sheet and opens the page; Back still only closes', async () => {
    vi.useFakeTimers();
    try {
      const { h, S, route } = await boot('#/library');
      let open = 0;
      S.currentMode = 'library';
      route.startRouting(() => (open > 0 ? (open -= 1, true) : false));

      open = 2;
      h.follow('#/analytics');
      await vi.runAllTimersAsync();
      expect(open).toBe(0);
      expect(S.currentMode).toBe('analytics');
      expect(h.hash).toBe('#/analytics');

      open = 1;
      h.back();
      expect(S.currentMode).toBe('analytics');
      expect(h.hash).toBe('#/analytics');
    } finally {
      vi.useRealTimers();
    }
  });

  it('stays on the page while a form asks about unsaved changes', async () => {
    vi.doMock('../public-src/components/confirm-dialog.js', () => ({ confirmDialogOpen: () => true }));
    try {
      const { h, S, route } = await boot('#/library');
      S.currentMode = 'library';
      route.startRouting(() => true);
      h.follow('#/analytics');
      expect(S.currentMode).toBe('library');
      expect(h.hash).toBe('#/library');
    } finally {
      vi.doUnmock('../public-src/components/confirm-dialog.js');
    }
  });
});

describe('routing wiring (#2408)', () => {
  const readSource = (rel: string): string => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8');

  it('passes the topbar machine switch to the router', () => {
    const boot = readSource('../public-src/boot/data.ts');
    expect(boot).toContain('startRouting(closeTopOverlay, showRoutedShotMachine, showCompareShot)');
    expect(boot).toContain('switchActiveMachine(String(resolveActiveMachineId(machineId)))');
    expect(boot).toContain('renderMachineSwitcher()');
  });

  it('passes the compare switch to the router', () => {
    const boot = readSource('../public-src/boot/data.ts');
    expect(boot).toContain("import { showCompareShot } from '../components/sidebar.js';");
  });

  it('resolves a held shot route once the whole shot list is in', () => {
    const shots = readSource('../public-src/views/shots/index.ts');
    expect(shots).toContain("import { bootRoute, resolveHeldRoute } from '../../components/route.js';");
    expect(shots).toMatch(/S\.allShotsLoaded = true;[\s\S]*?resolveHeldRoute\(\);/);
  });
});

describe('Back button (#2275)', () => {
  it('closes the open overlay first and keeps the view', async () => {
    const closer = vi.fn(() => true);
    const { h, S, route, switchMode } = await boot();
    route.startRouting(closer);
    S.currentMode = 'analytics';
    route.syncRoute();
    h.back();
    expect(closer).toHaveBeenCalledTimes(1);
    expect(switchMode).not.toHaveBeenCalled();
    expect(S.currentMode).toBe('analytics');
    expect(h.hash).toBe('#/analytics');
  });

  it('returns to the previous view when nothing is open', async () => {
    const { h, S, route, switchMode } = await boot();
    route.startRouting(() => false);
    S.currentMode = 'analytics';
    route.syncRoute();
    h.back();
    expect(switchMode).toHaveBeenCalledWith('shots');
    expect(S.currentMode).toBe('shots');
    expect(h.hash).toBe('#/shots/41');
  });

  it('leaves the app from its first entry once nothing is open', async () => {
    const { h, route } = await boot();
    route.startRouting(() => false);
    h.back();
    expect(h.left).toBe(true);
  });
});

describe('closeTopDialog (#2275)', () => {
  it('closes only the topmost open dialog', async () => {
    vi.resetModules();
    g.document = { activeElement: null, addEventListener: () => {}, removeEventListener: () => {} };
    const { attachDialogKeyboard, closeTopDialog } = await import('../public-src/components/dialog-a11y.js');
    const host = (): HTMLElement => ({ querySelectorAll: () => [], setAttribute: () => {}, hasAttribute: () => true, focus: () => {} }) as unknown as HTMLElement;
    const lower = vi.fn();
    const upper = vi.fn();
    const a = attachDialogKeyboard(host(), lower);
    const b = attachDialogKeyboard(host(), upper);
    expect(closeTopDialog()).toBe(true);
    expect(upper).toHaveBeenCalledTimes(1);
    expect(lower).not.toHaveBeenCalled();
    b.release();
    a.release();
    expect(closeTopDialog()).toBe(false);
  });
});
