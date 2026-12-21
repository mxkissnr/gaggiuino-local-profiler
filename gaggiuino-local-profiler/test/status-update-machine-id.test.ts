// status.ts's updateStatus(machineId) — #464. Before this, switching the
// active machine via the topbar switcher left #railStatusDot/#railMachineName
// showing the default machine (or stale data) until the next unparameterized
// 30s poll. updateStatus() now accepts an optional machineId and forwards it
// as ?machineId= on /api/status; omitting it (or passing 'all', the
// switcher's "all machines" value) must keep hitting the endpoint
// unparameterized, matching the existing "'all' == default machine"
// convention already used by views/live.ts's _isActiveMachineLiveCapable()
// and views/maintenance.ts's _effectiveScope().
//
// This repo has no jsdom/happy-dom dependency (vitest runs with
// environment: 'node') — build just enough of a fake document/fetch to
// exercise updateStatus(), mirroring the convention in
// test/bottom-nav-config.test.ts.
import { describe, it, expect, beforeEach, vi } from 'vitest';

// The fake server refuses the switch; its error message needs no DOM here.
vi.mock('../public-src/components/toast.js', () => ({ showToast: () => {} }));

// vitest's node environment has no browser globals; the stubs go through a
// loose view of globalThis (the same bridge test/dev-banner.test.ts uses)
// rather than satisfying Storage/Navigator/Document.
const g = globalThis as unknown as Record<string, unknown>;
const _store = new Map<string, string>();
g.localStorage = {
  getItem: (k: string) => _store.get(k) ?? null,
  setItem: (k: string, v: string) => { _store.set(k, String(v)); },
  removeItem: (k: string) => { _store.delete(k); },
};
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { updateStatus, toggleMachinePower } = await import('../public-src/components/status.js');

// Only the fields status.ts writes on the rail/topbar nodes it looks up.
interface FakeStatusElement {
  className: string;
  textContent: string;
  title: string;
  style: Record<string, string>;
  disabled: boolean;
  hidden?: boolean;
}

function makeFakeDocument() {
  const registry = new Map<string, FakeStatusElement>();
  function makeElement(): FakeStatusElement {
    return { className: '', textContent: '', title: '', style: {}, disabled: false, hidden: false };
  }
  return {
    getElementById: (id: string): FakeStatusElement => registry.get(id)!,
    _preRegister(id: string) {
      const el = makeElement();
      registry.set(id, el);
      return el;
    },
  };
}

describe('updateStatus(machineId) — #464', () => {
  let doc: ReturnType<typeof makeFakeDocument>;
  let fetchCalls: string[];
  let statusPayload: Record<string, unknown>;

  beforeEach(() => {
    doc = makeFakeDocument();
    ['statusDot', 'railStatusDot', 'syncTime', 'machineSubtitle', 'railMachineName',
     'glpVersionBadge', 'btnOrders', 'bnOrders', 'powerBtn', 'btnLive'].forEach(id => doc._preRegister(id));
    g.document = doc;
    S.primaryShotId = null;
    S.currentLang = 'en';
    S.activeMachineId = null;

    statusPayload = { lastSync: '2026-01-01T00:00:00.000Z', machineHostname: 'kitchen.local' };
    fetchCalls = [];
    // `json: async () => …` would trip @typescript-eslint/require-await.
    g.fetch = vi.fn((url: unknown) => {
      fetchCalls.push(String(url));
      if (String(url).startsWith('api/status')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve(statusPayload),
        } as unknown as Response);
      }
      return Promise.resolve({ ok: false } as unknown as Response); // api/switch
    });
  });

  // #1605: an argument-less call means "the machine the app is showing", so it
  // scopes to S.activeMachineId instead of the default machine. Without this, the
  // start-up call and the 30s poll overwrote a selected non-default machine's
  // status with the default machine's (#464 regression).
  it('scopes an argument-less call to the active machine, not the default machine', async () => {
    S.activeMachineId = 2;
    await updateStatus();
    expect(fetchCalls).toContain('api/status?machineId=2');
  });

  it('keeps an argument-less call unscoped when the active machine is "all"', async () => {
    S.activeMachineId = 'all';
    await updateStatus();
    expect(fetchCalls).toContain('api/status');
    expect(fetchCalls.some(u => u.includes('machineId'))).toBe(false);
  });

  it('omits the query param for the "all machines" switcher value passed explicitly', async () => {
    await updateStatus('all');
    expect(fetchCalls).toContain('api/status');
  });

  it('omits the query param when explicitly passed null', async () => {
    await updateStatus(null);
    expect(fetchCalls).toContain('api/status');
  });

  it('adds ?machineId=<id> for a concrete non-default machine id', async () => {
    await updateStatus(7);
    expect(fetchCalls).toContain('api/status?machineId=7');
  });

  it('refreshes railStatusDot/railMachineName from the scoped response instead of waiting for the next poll', async () => {
    doc.getElementById('railStatusDot').className = 'status-dot unknown';
    doc.getElementById('railMachineName').textContent = 'stale-default.local';

    await updateStatus(7);

    expect(doc.getElementById('railMachineName').textContent).toBe('kitchen.local');
    expect(doc.getElementById('railStatusDot').className).toBe('status-dot ok');
  });

  // #1454: the scoped response's machines[] entries drive the topbar name. The
  // subtitle follows the requested machineId, the rail follows it too (#2269),
  // and the firmware name wins over the GLP name.
  it('shows the requested machine firmware name in the subtitle and on the rail', async () => {
    statusPayload = {
      lastSync: '2026-01-01T00:00:00.000Z',
      machineHostname: 'kitchen.local',
      machineVersion: '1.2.3',
      machines: [
        { id: 1, name: 'Kitchen', isDefault: true },
        { id: 7, name: 'Second', firmwareName: 'GC-07' },
      ],
    };

    await updateStatus(7);

    expect(doc.getElementById('machineSubtitle').textContent).toBe('GC-07 · 1.2.3');
    expect(doc.getElementById('railMachineName').textContent).toBe('GC-07');
  });

  // #2269: lastSync and the machine-on duration describe the default machine
  // only, so the topbar sync text is hidden while another machine is selected.
  it('hides the sync time while a non-default machine is selected (#2269)', async () => {
    statusPayload = {
      lastSync: '2026-01-01T00:00:00.000Z',
      machineHostname: 'kitchen.local',
      machines: [
        { id: 1, name: 'Kitchen', isDefault: true },
        { id: 7, name: 'Second' },
      ],
    };

    await updateStatus(7);
    expect(doc.getElementById('syncTime').hidden).toBe(true);
    expect(doc.getElementById('railMachineName').textContent).toBe('Second');

    await updateStatus(1);
    expect(doc.getElementById('syncTime').hidden).toBe(false);
    expect(doc.getElementById('syncTime').textContent.length).toBeGreaterThan(0);
    expect(doc.getElementById('railMachineName').textContent).toBe('Kitchen');
  });

  it('falls back to the GLP name, then the hostname, when no firmware name is reported', async () => {
    statusPayload = {
      lastSync: '2026-01-01T00:00:00.000Z',
      machineHostname: 'kitchen.local',
      machines: [{ id: 1, name: 'Kitchen', isDefault: true }],
    };
    await updateStatus();
    expect(doc.getElementById('railMachineName').textContent).toBe('Kitchen');

    statusPayload = {
      lastSync: '2026-01-01T00:00:00.000Z',
      machineHostname: 'kitchen.local',
      machines: [{ id: 1, isDefault: true }],
    };
    await updateStatus();
    expect(doc.getElementById('railMachineName').textContent).toBe('kitchen.local');
  });

  // #2202: the power-switch read and toggle follow the active machine too, so
  // the topbar button and the Live-tab gate describe the machine the app shows
  // instead of always the default one.
  it('reads the power switch of the active machine', async () => {
    S.activeMachineId = 2;
    await updateStatus();
    expect(fetchCalls).toContain('api/switch?machineId=2');
  });

  it("reads the default machine's power switch for all machines", async () => {
    S.activeMachineId = 'all';
    await updateStatus();
    expect(fetchCalls).toContain('api/switch');
  });

  it('toggles the power switch of the active machine', async () => {
    S.activeMachineId = 2;
    await toggleMachinePower();
    expect(fetchCalls).toContain('api/switch/toggle?machineId=2');
  });

  it('toggles without machineId when all machines are shown', async () => {
    S.activeMachineId = 'all';
    await toggleMachinePower();
    expect(fetchCalls).toContain('api/switch/toggle');
    expect(fetchCalls.some(u => u.includes('machineId'))).toBe(false);
  });
});
