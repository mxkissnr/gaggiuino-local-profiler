import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';

// setup-wizard.ts imports state/index.ts/i18n.ts, which read localStorage/navigator
// at module load time — stub the minimum browser globals needed so the
// module graph can be imported under vitest's node environment (same pattern
// as test/profile-dialin-wizard.test.ts).
const store: Record<string, string> = {};
// globalThis carries the full DOM type; stub only the sliver state/index.ts reads.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= {
  getItem: (k: string) => (k in store ? store[k] : null),
  setItem: (k: string, v: string) => { store[k] = v; },
  removeItem: (k: string) => { delete store[k]; },
};
g.navigator ??= { language: 'en-US' };

const { S, setState } = await import('../public-src/state/index.js');
const { shouldOpenSetupWizard, syncInstallId, openSetupWizard, closeSetupWizard, setupWizardGetStarted, setupWizardRestore } = await import('../public-src/views/setup-wizard.js');

const COMPLETED_KEY  = 'glp_setup_wizard_completed';
const INSTALL_ID_KEY = 'glp_install_id';

describe('shouldOpenSetupWizard (#744, #746)', () => {

  beforeEach(() => {
    delete store[COMPLETED_KEY];
  });

  it('opens when there are zero machines and the wizard was never completed', () => {
    expect(shouldOpenSetupWizard([])).toBe(true);
  });

  // #746: registry.ensureDefaultMachine() always seeds an empty-host default
  // machine #1 on a fresh DB, so a real fresh install's machines array is
  // [{ host: '' }], never []. The wizard must still trigger on that shape —
  // this is the exact case that shipped broken (machineCount === 0 was never
  // true in the real world).

  it('opens when the only machine is the auto-seeded default with no host set', () => {
    expect(shouldOpenSetupWizard([{ id: 1, host: '' }])).toBe(true);
    expect(shouldOpenSetupWizard([{ id: 1, host: null }])).toBe(true);
  });

  it('does not open once at least one machine has a configured host', () => {
    expect(shouldOpenSetupWizard([{ id: 1, host: '192.168.1.50' }])).toBe(false);
    expect(shouldOpenSetupWizard([{ id: 1, host: '' }, { id: 2, host: '192.168.1.51' }])).toBe(false);
  });

  it('does not open once the wizard was completed, even with zero machines', () => {
    localStorage.setItem(COMPLETED_KEY, '1');
    expect(shouldOpenSetupWizard([])).toBe(false);
  });
});

// #748: the connect->done auto-advance used to subscribe to the generic
// 'machines' state, which testMachineForm()'s implicit save-before-test also
// triggers (via loadMachines()) — that closed/advanced the wizard the moment
// the user clicked "Test connection", before they ever saw the result. It
// now subscribes to 'machineExplicitSave', a signal only saveMachineForm()
// sets. document.getElementById('swBody') returning nothing here makes
// renderSetupWizard() a no-op past the state change, so these tests can
// drive the subscription without a full DOM.
describe('setup wizard connect->done auto-advance (#748)', () => {
  g.document ??= { getElementById: () => undefined };

  beforeEach(() => {
    S.setupWizardOpen = true;
    S.setupWizardStep = 'connect';
  });

  it('advances to done on an explicit save (machineExplicitSave signal)', () => {
    setState('machineExplicitSave' as Parameters<typeof setState>[0], 42);
    expect(S.setupWizardStep).toBe('done');
  });

  it('does NOT advance on a plain "machines" state update (e.g. Test connection\'s implicit save)', () => {
    setState('machines', [{ id: 1, isDefault: true, host: '192.168.1.50' }]);
    expect(S.setupWizardStep).toBe('connect');
  });

  it('ignores machineExplicitSave when the wizard is not open or not on the connect step', () => {
    S.setupWizardOpen = false;
    setState('machineExplicitSave' as Parameters<typeof setState>[0], 42);
    expect(S.setupWizardStep).toBe('connect');

    S.setupWizardOpen = true;
    S.setupWizardStep = 'welcome';
    setState('machineExplicitSave' as Parameters<typeof setState>[0], 42);
    expect(S.setupWizardStep).toBe('welcome');
  });
});

// #750: glp_setup_wizard_completed lives in the browser, not the app's DB —
// a Supervisor-level "delete add-on data" wipes the DB server-side but
// leaves localStorage untouched, so a stale completed flag could otherwise
// suppress the wizard forever after a genuine fresh start.
describe('syncInstallId (#750)', () => {

  beforeEach(() => {
    delete store[COMPLETED_KEY];
    delete store[INSTALL_ID_KEY];
  });

  // #757: this used to be a no-op ("nothing stored yet, nothing to compare")
  // -- but glp_install_id never existed before this feature shipped, so
  // *every* browser's very first call has nothing stored, including the
  // exact case this feature exists for (an already-stale completed flag
  // from before the fix, now hitting a genuine data wipe). Must clear here.

  it('clears the completed flag on the very first call too (no locally-remembered id yet)', () => {
    localStorage.setItem(COMPLETED_KEY, '1');
    syncInstallId('install-a');
    expect(localStorage.getItem(COMPLETED_KEY)).toBe(null);
    expect(localStorage.getItem(INSTALL_ID_KEY)).toBe('install-a');
  });

  it('leaves the completed flag alone when the installId is unchanged', () => {
    syncInstallId('install-a');
    localStorage.setItem(COMPLETED_KEY, '1');
    syncInstallId('install-a');
    expect(localStorage.getItem(COMPLETED_KEY)).toBe('1');
  });

  it('clears the completed flag when the installId changed (DB was wiped/recreated)', () => {
    syncInstallId('install-a');
    localStorage.setItem(COMPLETED_KEY, '1');
    syncInstallId('install-b');
    expect(localStorage.getItem(COMPLETED_KEY)).toBe(null);
    expect(localStorage.getItem(INSTALL_ID_KEY)).toBe('install-b');
  });

  it('is a no-op when installId is missing (e.g. an old backend before #750)', () => {
    localStorage.setItem(COMPLETED_KEY, '1');
    syncInstallId(undefined);
    expect(localStorage.getItem(COMPLETED_KEY)).toBe('1');
    expect(localStorage.getItem(INSTALL_ID_KEY)).toBe(null);
  });
});

// #2301/#2282/#2281: a fake document just big enough for the wizard dialog:
// the overlay, its step body, the backup file input and the keydown listeners.
// Every other id (the machine form card, the connect slot) is missing, so the
// connect step renders its shell only.

type KeyHandler = (e: KeyboardEvent) => void;

interface FakeNode {
  innerHTML: string;
  style: Record<string, string>;
  focus: ReturnType<typeof vi.fn>;
  click: ReturnType<typeof vi.fn>;
  classList: { add: (t: string) => void; remove: (t: string) => void; contains: (t: string) => boolean };
  setAttribute: (name: string, value: string) => void;
  hasAttribute: (name: string) => boolean;
  querySelectorAll: () => FakeNode[];
}

function fakeNode(): FakeNode {
  const tokens = new Set<string>();
  return {
    innerHTML: '',
    style: {},
    focus: vi.fn(),
    click: vi.fn(),
    classList: { add: t => { tokens.add(t); }, remove: t => { tokens.delete(t); }, contains: t => tokens.has(t) },
    setAttribute: () => { /* not read here */ },
    hasAttribute: () => false,
    querySelectorAll: () => [],
  };
}

function installWizardDom() {
  const modal = fakeNode();
  const body = fakeNode();
  const restoreInput = fakeNode();
  const firstButton = fakeNode();
  const closeButton = fakeNode();
  const opener = fakeNode();
  // The rendered step's first control, and the dialog's own Tab order (the header X first).
  body.querySelectorAll = () => [firstButton];
  modal.querySelectorAll = () => [closeButton, firstButton];
  const els: Record<string, FakeNode> = { setupWizardModal: modal, swBody: body, backupRestoreInput: restoreInput };
  const listeners: Record<string, KeyHandler[]> = {};
  g.document = {
    activeElement: opener,
    body: fakeNode(),
    getElementById: (id: string) => els[id] ?? null,
    addEventListener: (type: string, fn: KeyHandler) => { (listeners[type] ||= []).push(fn); },
    removeEventListener: (type: string, fn: KeyHandler) => { listeners[type] = (listeners[type] ?? []).filter(f => f !== fn); },
    contains: () => true,
  };
  return { modal, body, restoreInput, firstButton, closeButton, opener, listeners };
}

describe('setup wizard dialog (#2301, #2282, #2281)', () => {
  let previousDocument: unknown;

  beforeEach(() => {
    previousDocument = g.document;
  });

  afterEach(() => {
    closeSetupWizard();
    delete store[COMPLETED_KEY];
    g.document = previousDocument;
  });

  it('shows the welcome title only in the header bar, not again above the text (#2301)', () => {
    const { body } = installWizardDom();
    openSetupWizard();
    expect(body.innerHTML).toContain('data-action="setup-wizard-get-started"');
    expect(body.innerHTML).not.toContain('card-title');
    expect(body.innerHTML).not.toContain('Welcome to Gaggiuino Local Profiler');
  });

  it('sizes the dialog to its content (#2301)', () => {
    const index = readFileSync(new URL('../public-src/index.html', import.meta.url), 'utf8');
    const css = readFileSync(new URL('../public-src/style.css', import.meta.url), 'utf8');
    expect(index).toContain('<div class="guided-maint-modal dialin-wizard-modal setup-wizard-modal">');
    expect(css).toMatch(/\.setup-wizard-modal\s*\{\s*height:\s*auto;\s*\}/);
  });

  it('is a modal dialog named by its header title (#2282)', () => {
    const index = readFileSync(new URL('../public-src/index.html', import.meta.url), 'utf8');
    expect(index).toContain('<div id="setupWizardModal" class="guided-maint-overlay" style="display:none" role="dialog" aria-modal="true" aria-labelledby="setupWizardTitle">');
    expect(index).toContain('<h3 class="lib-sheet-bar-title" data-i18n="setup_wizard_title" id="setupWizardTitle">');
  });

  it('moves focus to the first button of the welcome step when it opens (#2282)', () => {
    const { firstButton, listeners } = installWizardDom();
    openSetupWizard();
    expect(firstButton.focus).toHaveBeenCalledTimes(1);
    expect(listeners.keydown ?? []).toHaveLength(1);
  });

  it('closes on Escape and returns focus to the opener (#2282)', () => {
    const { modal, opener, listeners } = installWizardDom();
    openSetupWizard();
    listeners.keydown?.[0]?.({ key: 'Escape', preventDefault: vi.fn() } as unknown as KeyboardEvent);
    expect(S.setupWizardOpen).toBe(false);
    expect(modal.style.display).toBe('none');
    expect(opener.focus).toHaveBeenCalledTimes(1);
    expect(listeners.keydown ?? []).toHaveLength(0);
  });

  it('keeps Tab inside the dialog (#2282)', () => {
    const { closeButton, listeners } = installWizardDom();
    openSetupWizard();
    const preventDefault = vi.fn();
    listeners.keydown?.[0]?.({ key: 'Tab', shiftKey: false, preventDefault } as unknown as KeyboardEvent);
    expect(closeButton.focus).toHaveBeenCalledTimes(1);
    expect(preventDefault).toHaveBeenCalledTimes(1);
  });

  it('returns focus to the opener when closed with the header X (#2282)', () => {
    const { opener, listeners } = installWizardDom();
    openSetupWizard();
    closeSetupWizard();
    expect(opener.focus).toHaveBeenCalledTimes(1);
    expect(listeners.keydown ?? []).toHaveLength(0);
  });

  it('moves focus to the first control of the next step on a step change (#2282)', () => {
    const { firstButton } = installWizardDom();
    openSetupWizard();
    firstButton.focus.mockClear();
    setupWizardGetStarted();
    expect(S.setupWizardStep).toBe('connect');
    expect(firstButton.focus).toHaveBeenCalledTimes(1);
  });

  it('offers restoring a backup as the second welcome option (#2281)', () => {
    const { body } = installWizardDom();
    openSetupWizard();
    expect(body.innerHTML).toContain('<button type="button" class="btn btn--tonal" data-action="setup-wizard-restore">Restore backup</button>');
  });

  it('opens the backup file picker and keeps the wizard open (#2281)', () => {
    const { restoreInput } = installWizardDom();
    openSetupWizard();
    setupWizardRestore();
    expect(restoreInput.click).toHaveBeenCalledTimes(1);
    expect(S.setupWizardOpen).toBe(true);
  });

  it('routes the restore action through the click delegation (#2281)', () => {
    const delegation = readFileSync(new URL('../public-src/boot/delegation.ts', import.meta.url), 'utf8');
    expect(delegation).toMatch(/case 'setup-wizard-restore':\s+setupWizardRestore\(\); break;/);
  });
});
