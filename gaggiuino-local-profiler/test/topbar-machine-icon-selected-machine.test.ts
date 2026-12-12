// #1201: SSE live data describes the default machine only, so the topbar
// icon must ignore it while another machine is selected and follow the
// machine-scoped /api/status reachability instead.
import { describe, it, expect, beforeEach } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { renderTopbarMachineIcon, handleTopbarLiveSnapshotEvent, handleTopbarPreheatUpdateEvent, syncTopbarMachineIconFallback, openEasterEggPanel } =
  await import('../public-src/components/topbar-machine-icon.js');

function makeHost() {
  const cls = new Set<string>();
  const attrs = new Map<string, string>();
  const svg = { setAttribute: (name: string, value: string) => { attrs.set(name, value); } };
  return {
    set className(_v: string) { cls.clear(); },
    firstChild: null as unknown,
    firstElementChild: null as { setAttribute: (name: string, value: string) => void } | null,
    attrs,
    classList: {
      add: (...c: string[]) => c.forEach(x => cls.add(x)),
      remove: (...c: string[]) => c.forEach(x => cls.delete(x)),
    },
    querySelector: () => null,
    set innerHTML(_v: string) { this.firstChild = {}; this.firstElementChild = svg; },
    has: (c: string) => cls.has(c),
  };
}

describe('topbar machine icon follows the selected machine (#1201)', () => {
  let el: ReturnType<typeof makeHost>;
  const state = S as unknown as Record<string, unknown>;

  beforeEach(() => {
    el = makeHost();
    g.document = { getElementById: (id: string) => (id === 'topbarMachineIcon' ? el : null) };
    state.machines = [{ id: 1, isDefault: true }, { id: 2, isDefault: false }];
    state.activeMachineId = 1;
    state.sseActive = true;
    renderTopbarMachineIcon();
  });

  it('default machine: SSE snapshot drives the icon and the fallback stays out', () => {
    handleTopbarLiveSnapshotEvent({ isLive: true });
    expect(el.has('is-brewing')).toBe(true);
    syncTopbarMachineIconFallback(false);
    expect(el.has('is-brewing')).toBe(true);
  });

  it('non-default machine: SSE is ignored, the fallback drives the icon even with SSE active', () => {
    state.activeMachineId = 2;
    renderTopbarMachineIcon();
    handleTopbarLiveSnapshotEvent({ isLive: true });
    expect(el.has('is-brewing')).toBe(false);
    syncTopbarMachineIconFallback(true);
    expect(el.has('is-on')).toBe(true);
    syncTopbarMachineIconFallback(false);
    expect(el.has('is-on')).toBe(false);
  });

  // #2247: a Live tab watching machine 2 puts its payloads on the same stream.
  it("a watched machine's snapshot never drives the default machine's icon", () => {
    // The module remembers the previous test's snapshot; start from an idle one.
    handleTopbarLiveSnapshotEvent({ isLive: false, machineId: 1 });
    handleTopbarLiveSnapshotEvent({ isLive: true, machineId: 2 });
    expect(el.has('is-brewing')).toBe(false);
    handleTopbarLiveSnapshotEvent({ isLive: true, machineId: 1 });
    expect(el.has('is-brewing')).toBe(true);
  });

  it("another machine's snapshot does not replace the remembered default snapshot", () => {
    handleTopbarLiveSnapshotEvent({ isLive: true, machineId: 1 });
    handleTopbarLiveSnapshotEvent({ isLive: false, machineId: 2 });
    state.activeMachineId = 2;
    renderTopbarMachineIcon();
    syncTopbarMachineIconFallback(false);
    state.activeMachineId = 1;
    renderTopbarMachineIcon();
    expect(el.has('is-brewing')).toBe(true);
  });

  // #2433: the decorative live readout inside the button must not be announced.
  it('marks the animated readout aria-hidden (#2433)', () => {
    const fresh = makeHost();
    g.document = { getElementById: (id: string) => (id === 'topbarMachineIcon' ? fresh : null) };
    handleTopbarLiveSnapshotEvent({ isLive: false, machineId: 1 });
    renderTopbarMachineIcon();
    expect(fresh.firstElementChild).not.toBe(null);
    expect(fresh.attrs.get('aria-hidden')).toBe('true');

    // A machine switch rebuilds the SVG; the fresh readout must be hidden too.
    fresh.attrs.clear();
    state.machines = [{ id: 1, isDefault: true }, { id: 2, isDefault: false }, { id: 3, isDefault: false }];
    state.activeMachineId = 3;
    renderTopbarMachineIcon();
    expect(fresh.attrs.get('aria-hidden')).toBe('true');
  });

  it('switching back to the default re-applies the last snapshot', () => {
    handleTopbarLiveSnapshotEvent({ isLive: true });
    state.activeMachineId = 2;
    renderTopbarMachineIcon();
    syncTopbarMachineIconFallback(false);
    state.activeMachineId = 1;
    renderTopbarMachineIcon();
    expect(el.has('is-brewing')).toBe(true);
  });

  // #1383: a preheat event carries no reachability of its own, so it must not
  // drop the snapshot that already told us the machine is off.
  it('machine off: a preheat event does not re-light the icon', () => {
    handleTopbarLiveSnapshotEvent({ machineReachable: false });
    expect(el.has('is-on')).toBe(false);
    handleTopbarPreheatUpdateEvent({ ready: false, remaining: 120, pct: 0 });
    expect(el.has('is-on')).toBe(false);
    expect(el.has('is-heating')).toBe(false);
  });

  // #1385: unknown reachability (undefined) must leave the fallback dark too.
  it('non-default machine: unknown reachability keeps the fallback off', () => {
    state.activeMachineId = 2;
    renderTopbarMachineIcon();
    syncTopbarMachineIconFallback(undefined);
    expect(el.has('is-on')).toBe(false);
  });

  // #1383 review: the easter-egg panel renders its own icon from a null live
  // snapshot plus the last preheat. Unknown reachability now resolves off,
  // which this decorative, always-coloured panel renders as its steady 'hot'
  // look -- never dark and no longer the old `heating` animation.
  it('easter-egg panel icon shows the steady hot look for a null snapshot with an active preheat', () => {
    const panelIcon = makeHost();
    const panel = { style: {} as Record<string, string> };
    g.document = {
      getElementById: (id: string) => (id === 'easterEggPanel' ? panel : id === 'easterEggPanelIcon' ? panelIcon : null),
    };

    handleTopbarPreheatUpdateEvent({ ready: false, remaining: 1200, pct: 0 });
    openEasterEggPanel();

    expect(panelIcon.has('is-on')).toBe(true);
    expect(panelIcon.has('is-hot')).toBe(true);
    expect(panelIcon.has('is-heating')).toBe(false);
  });
});
