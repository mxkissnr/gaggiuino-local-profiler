import { describe, it, expect, vi, beforeEach } from 'vitest';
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
  const selectShot = vi.fn((id: number) => { S.primaryShotId = id; route.syncRoute(); });
  g.window = {
    addEventListener: (type: string, fn: () => void) => { if (type === 'popstate') h.popListeners.push(fn); },
    switchMode,
    selectShot,
  };
  return { h, S, route, switchMode, selectShot, showToast };
}

describe('route parsing (#2275)', () => {
  it('parses view and shot routes', async () => {
    const { route } = await boot();
    expect(route.parseRoute('#/analytics')).toEqual({ mode: 'analytics', shotId: null });
    expect(route.parseRoute('#/shots/42')).toEqual({ mode: 'shots', shotId: 42 });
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
});

describe('routing wiring (#2408)', () => {
  const readSource = (rel: string): string => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8');

  it('passes the topbar machine switch to the router', () => {
    const boot = readSource('../public-src/boot/data.ts');
    expect(boot).toContain('startRouting(closeTopOverlay, showRoutedShotMachine)');
    expect(boot).toContain('switchActiveMachine(String(resolveActiveMachineId(machineId)))');
    expect(boot).toContain('renderMachineSwitcher()');
  });

  it('resolves a held shot route once the whole shot list is in', () => {
    const shots = readSource('../public-src/views/shots/index.ts');
    expect(shots).toContain("import { resolveHeldRoute } from '../../components/route.js';");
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
