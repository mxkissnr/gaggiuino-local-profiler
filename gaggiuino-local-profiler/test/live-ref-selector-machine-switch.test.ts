// #1759: switching the machine used to leave the Live tab's "Reference"
// dropdown listing the previous machine's shots, because the selector is
// only rebuilt when the Live tab is entered.
import { describe, it, expect, vi, beforeEach } from 'vitest';

// machines-settings.ts reads localStorage at module import time; stub the
// browser globals the way the other machine-switch tests do.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

const win = globalThis as unknown as {
  populateRefSelector: ReturnType<typeof vi.fn>;
  connectLiveStream: ReturnType<typeof vi.fn>;
};

const { S } = await import('../public-src/state/index.js');
const { applyActiveMachineChange } = await import('../public-src/components/machines-settings.js');

// applyActiveMachineChange() fires a few unrelated follow-up requests
// (profile list, status poll); they only need to resolve cleanly.
g.fetch = () => Promise.resolve({ ok: true, json: () => Promise.resolve({}) });

describe('reference dropdown follows a machine switch (#1759)', () => {
  beforeEach(() => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    S.allShots = [];
    S.activeMachineId = 2;
    win.populateRefSelector = vi.fn();
    win.connectLiveStream = vi.fn();
  });

  it('rebuilds the Live reference dropdown when the machine changes', () => {
    S.currentMode = 'live';

    applyActiveMachineChange();

    expect(win.populateRefSelector).toHaveBeenCalledTimes(1);
  });

  it('leaves the reference dropdown alone on other tabs', () => {
    S.currentMode = 'shots';

    applyActiveMachineChange();

    expect(win.populateRefSelector).not.toHaveBeenCalled();
  });
});

// #2451: the sidebar render writes the address (syncRoute), so it must see the
// shot the switch shows, in both directions.
describe('address follows a machine switch on a shot page (#2451)', () => {
  beforeEach(() => {
    g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
    S.currentMode = 'shots';
    S.allShots = [
      { id: 332, machineId: 1 },
      { id: 20000036, machineId: 2 },
    ] as unknown as typeof S.allShots;
  });

  it('renders the sidebar with the shot of the new machine', () => {
    const seen: Array<number | null> = [];
    (globalThis as unknown as { renderSidebar: () => void }).renderSidebar = () => { seen.push(S.primaryShotId); };

    S.primaryShotId = 332;
    S.activeMachineId = 2;
    applyActiveMachineChange();
    expect(seen.at(-1)).toBe(20000036);

    S.activeMachineId = 1;
    applyActiveMachineChange();
    expect(seen.at(-1)).toBe(332);
    delete (globalThis as unknown as { renderSidebar?: () => void }).renderSidebar;
  });
});

describe('switching to a machine without shots', () => {
  it('shows the empty state instead of the other machine\'s shot, and comes back', () => {
    const els: Record<string, { style: { display: string } }> = {
      'empty-state': { style: { display: 'none' } }, 'chart-area': { style: { display: 'flex' } },
    };
    g.document = { getElementById: (id: string) => els[id], querySelectorAll: () => [] };
    S.currentMode = 'shots';
    S.allShots = [{ id: 332, machineId: 1 }] as unknown as typeof S.allShots;
    S.primaryShotId = 332;

    S.activeMachineId = 2;
    applyActiveMachineChange();
    expect(S.primaryShotId).toBeNull();
    expect([els['empty-state']!.style.display, els['chart-area']!.style.display]).toEqual(['flex', 'none']);

    S.activeMachineId = 1;
    applyActiveMachineChange();
    expect(S.primaryShotId).toBe(332);
    expect([els['empty-state']!.style.display, els['chart-area']!.style.display]).toEqual(['none', 'flex']);
  });
});
