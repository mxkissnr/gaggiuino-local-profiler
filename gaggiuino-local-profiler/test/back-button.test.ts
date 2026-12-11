import { describe, it, expect, vi, beforeEach } from 'vitest';

// #2275: Back closes the topmost open layer before the router changes the
// view. Every layer module is mocked; each close records its name, and the
// fake document says which modal, sheet or drawer is open.

const h = vi.hoisted(() => ({
  calls: [] as string[],
  dialog: false,
  beanForm: false,
  beanSheet: null as number | null,
  phone: true,
}));

vi.mock('../public-src/components/dialog-a11y.js', () => ({
  closeTopDialog: (): boolean => { if (!h.dialog) return false; h.calls.push('dialog'); return true; },
}));
vi.mock('../public-src/components/flavor-wheel.js', () => ({ closeFlavorWheel: () => { h.calls.push('flavor-wheel'); } }));
vi.mock('../public-src/components/sidebar.js', () => ({ closeShotDrawer: () => { h.calls.push('drawer'); } }));
vi.mock('../public-src/components/bottom-nav.js', () => ({ closeMoreSheet: () => { h.calls.push('more-sheet'); } }));
vi.mock('../public-src/components/sheet-swipe.js', () => ({ isPhoneSheetWidth: () => h.phone }));
vi.mock('../public-src/views/profile-dialin-wizard.js', () => ({ closeProfileDialinWizard: () => { h.calls.push('profile-dialin-wizard'); } }));
vi.mock('../public-src/views/maintenance.js', () => ({ closeGuidedMaint: () => { h.calls.push('guided-maint'); } }));
vi.mock('../public-src/views/library/bean-form-sheet.js', () => ({
  beanFormOpen: () => h.beanForm,
  requestCloseBeanForm: (): boolean => { h.calls.push('bean-form'); return true; },
}));
vi.mock('../public-src/views/library/bean-sheet.js', () => ({
  sheetBeanId: () => h.beanSheet,
  requestCloseBeanSheet: () => { h.calls.push('bean-sheet'); },
}));
vi.mock('../public-src/boot/settings-page.js', () => ({ closeSettingsPage: () => { h.calls.push('settings-page'); } }));

interface FakeEl { style: { display: string }; classes: Set<string>; classList: { contains: (c: string) => boolean }; dataset: Record<string, string> }

const els = new Map<string, FakeEl>();
function el(id: string): FakeEl {
  let e = els.get(id);
  if (!e) {
    const classes = new Set<string>();
    e = { style: { display: 'none' }, classes, classList: { contains: (c: string) => classes.has(c) }, dataset: {} };
    els.set(id, e);
  }
  return e;
}

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.document = { getElementById: (id: string) => el(id) };

const { S } = await import('../public-src/state/index.js');
const { closeTopOverlay } = await import('../public-src/boot/back-button.js');

beforeEach(() => {
  els.clear();
  h.calls = [];
  h.dialog = false;
  h.beanForm = false;
  h.beanSheet = null;
  h.phone = true;
  S.currentMode = 'shots';
});

describe('closeTopOverlay (#2275)', () => {
  it('closes the topmost dialog before any sheet', () => {
    h.dialog = true;
    h.beanSheet = 5;
    expect(closeTopOverlay()).toBe(true);
    expect(h.calls).toEqual(['dialog']);
  });

  it('closes the flavor wheel before the bean sheet under it', () => {
    el('flavorWheelModal').style.display = 'flex';
    h.beanSheet = 5;
    expect(closeTopOverlay()).toBe(true);
    expect(h.calls).toEqual(['flavor-wheel']);
  });

  it('closes the bean form before the bean sheet', () => {
    h.beanForm = true;
    h.beanSheet = 5;
    expect(closeTopOverlay()).toBe(true);
    expect(h.calls).toEqual(['bean-form']);
  });

  // #2418: the dial-in wizard sits on the shared dialog stack, so Back
  // reaches it through closeTopDialog, not through a layer of its own.
  it('leaves the dial-in wizard to the shared dialog stack', () => {
    el('dialinWizardModal').style.display = 'flex';
    expect(closeTopOverlay()).toBe(false);
    expect(h.calls).toEqual([]);
  });

  it('closes the shot drawer', () => {
    el('sidebar').classes.add('sidebar-drawer-open');
    expect(closeTopOverlay()).toBe(true);
    expect(h.calls).toEqual(['drawer']);
  });

  it('closes a settings sub-page on a phone', () => {
    S.currentMode = 'settings';
    el('settings-view').dataset.page = 'machines';
    expect(closeTopOverlay()).toBe(true);
    expect(h.calls).toEqual(['settings-page']);
  });

  it('keeps a settings page open on a wide screen', () => {
    S.currentMode = 'settings';
    h.phone = false;
    el('settings-view').dataset.page = 'machines';
    expect(closeTopOverlay()).toBe(false);
    expect(h.calls).toEqual([]);
  });

  it('reports false when nothing is open', () => {
    expect(closeTopOverlay()).toBe(false);
    expect(h.calls).toEqual([]);
  });
});
