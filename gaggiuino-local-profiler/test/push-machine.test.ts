// #2602: a machine of type "other" sends its shots to GLP itself. GLP never
// connects to it, so it counts as set up without a host, and Live is offered
// only while the shown machine has a connection.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {} });
vi.stubGlobal('window', globalThis);

type El = { style: { display: string }; disabled: boolean; title: string; className: string };
const els: Record<string, El> = {};
const el = (id: string): El => (els[id] ??= { style: { display: '' }, disabled: false, title: '', className: '' });
vi.stubGlobal('document', { getElementById: el, querySelectorAll: () => [], addEventListener: () => {} });

const { S } = await import('../public-src/state/index.js');
const { activeMachineIsPush } = await import('../public-src/shared/push-machine.js');
const { noMachineConfigured } = await import('../public-src/components/onboarding.js');
const { settingsVerdictTitle } = await import('../public-src/components/topbar-machine-icon.js');
const { updatePowerButton } = await import('../public-src/components/status.js');

const gaggiuino = { id: 1, name: 'Classic', type: 'gaggiuino', host: 'machine.local', isDefault: true };
const other = { id: 2, name: 'Lever', type: 'other', host: '', isDefault: false };

describe('a machine that sends its shots itself (#2602)', () => {
  beforeEach(() => { S.currentLang = 'en'; S.machines = [gaggiuino, other] as typeof S.machines; });
  afterEach(() => { S.machines = []; S.activeMachineId = null; });

  it('counts as a set-up machine although it has no host', () => {
    expect(noMachineConfigured([other])).toBe(false);
    expect(noMachineConfigured([{ ...other, type: 'gaggiuino' }])).toBe(true);
    expect(settingsVerdictTitle(other, 'off')).toBe('Lever sends its shots to GLP');
  });

  it('is the shown machine when selected, or as default under "all"', () => {
    S.activeMachineId = 2;
    expect(activeMachineIsPush()).toBe(true);
    S.activeMachineId = 'all';
    expect(activeMachineIsPush()).toBe(false);
    S.machines = [{ ...other, isDefault: true }] as typeof S.machines;
    expect(activeMachineIsPush()).toBe(true);
  });

  it.each([{ configured: false }, { configured: true, state: true }])('hides Live while it is shown (%o)', sw => {
    S.activeMachineId = 2;
    updatePowerButton(sw);
    expect([el('btnLive').style.display, el('bnLive').style.display]).toEqual(['none', 'none']);
    S.activeMachineId = 1;
    updatePowerButton(sw);
    expect([el('btnLive').style.display, el('bnLive').style.display]).toEqual(['', '']);
  });
});
