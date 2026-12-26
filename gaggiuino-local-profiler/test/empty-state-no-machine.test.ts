// #2283: the empty shot list tells "no machine set up yet" apart from "machine
// not reachable" and offers a way to Settings > Machines.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

interface FakeEl {
  hidden: boolean;
  style: { display?: string };
}

interface FakeEls {
  emptyStateDesc: FakeEl;
  emptyStateSetup: FakeEl;
  'onboarding-panel': FakeEl;
}

let els: FakeEls;

async function load() {
  // Fresh module instances per test: onboarding.ts remembers whether the
  // machine list has loaded, and S is a module singleton.
  vi.resetModules();
  const state = await import('../public-src/state/index.js');
  const onboarding = await import('../public-src/components/onboarding.js');
  return { ...state, ...onboarding };
}

beforeEach(() => {
  els = {
    emptyStateDesc: { hidden: false, style: {} },
    emptyStateSetup: { hidden: true, style: {} },
    'onboarding-panel': { hidden: false, style: { display: 'none' } },
  };
  vi.stubGlobal('document', {
    getElementById: (id: string) => (els as unknown as Record<string, FakeEl | undefined>)[id] ?? null,
  });
});

afterEach(() => { vi.unstubAllGlobals(); });

describe('empty shot list without a machine (#2283)', () => {
  it('noMachineConfigured is true only while no machine has a host', async () => {
    const { noMachineConfigured } = await load();
    expect(noMachineConfigured([])).toBe(true);
    expect(noMachineConfigured([{ id: 1, host: '' }])).toBe(true);
    expect(noMachineConfigured([{ id: 1, host: '' }, { id: 2, host: 'gaggiuino.local' }])).toBe(false);
  });

  it('keeps the reachability hint until the machine list has loaded', async () => {
    const { updateOnboardingPanel } = await load();
    updateOnboardingPanel();
    expect(els.emptyStateDesc.hidden).toBe(false);
    expect(els.emptyStateSetup.hidden).toBe(true);
  });

  it('shows the set-up hint and button when no machine has an address', async () => {
    const { S, setState } = await load();
    S.shots = [];
    S.allShotsLoaded = true;
    S.machineReachable = false;
    setState('machines', [{ id: 1, host: '', isDefault: true }]);
    expect(els.emptyStateDesc.hidden).toBe(true);
    expect(els.emptyStateSetup.hidden).toBe(false);
    expect(els['onboarding-panel'].style.display).toBe('none');
  });

  it('shows the reachability hint and panel once a machine has an address', async () => {
    const { S, setState } = await load();
    S.shots = [];
    S.allShotsLoaded = true;
    S.machineReachable = false;
    setState('machines', [{ id: 1, host: '', isDefault: true }]);
    setState('machines', [{ id: 1, host: '192.168.1.50', isDefault: true }]);
    expect(els.emptyStateDesc.hidden).toBe(false);
    expect(els.emptyStateSetup.hidden).toBe(true);
    expect(els['onboarding-panel'].style.display).toBe('flex');
  });

  it('the set-up button opens Settings > Machines', () => {
    const read = (rel: string) => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8');
    const index = read('../public-src/index.html');
    expect(index).toContain('<div id="emptyStateSetup" class="empty-state-setup" hidden>');
    expect(index).toContain('id="emptyStateSetupBtn" data-action="goto-settings" data-page="machines" data-i18n="empty_setup_machine_btn"');
    expect(index).toContain('<p id="emptyStateDesc" data-i18n="empty_desc">');
    const delegation = read('../public-src/boot/delegation.ts');
    expect(delegation).toContain("case 'goto-settings':      switchMode('settings'); if (el.dataset.page) openSettingsPage(el.dataset.page); break;");
  });
});
