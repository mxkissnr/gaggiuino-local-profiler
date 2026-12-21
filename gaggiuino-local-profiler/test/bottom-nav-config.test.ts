import { describe, it, expect, beforeEach, afterEach } from 'vitest';

// bottom-nav.ts's import chain touches state/index.ts/i18n.ts (localStorage/
// navigator at module load time) — stub the minimum browser globals so the
// module graph can be imported under vitest's node environment, same
// pattern as test/sidebar-month-toggle.test.ts.
// Unlike those, we need a *real* backing store (not an always-null stub)
// since this whole feature is localStorage-driven — a small in-memory
// Map-backed implementation, reset per test in beforeEach. The browser
// globals go through a loose view of globalThis (the same bridge
// test/dev-banner.test.ts uses) rather than satisfying Storage/Navigator.
const g = globalThis as unknown as Record<string, unknown>;
const _store = new Map<string, string>();
g.localStorage = {
  getItem: (k: string) => _store.get(k) ?? null,
  setItem: (k: string, v: string) => { _store.set(k, String(v)); },
  removeItem: (k: string) => { _store.delete(k); },
};
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const {
  STORAGE_KEY, MAX_MAIN_BAR, DEFAULT_MAIN_BAR, ALL_IDS,
  getBottomNavConfig, setBottomNavConfig, computeSettingsRows, renderBottomNav,
  applyBottomNavActiveState, renderBottomNavSettings,
} = await import('../public-src/components/bottom-nav.js');
const { updatePowerButton } = await import('../public-src/components/status.js');

beforeEach(() => {
  _store.clear();
  S.currentMode = 'shots';
});

describe('getBottomNavConfig — parse/fallback (#443)', () => {
  it('reproduces exactly today\'s fixed set when the key is missing', () => {
    expect(getBottomNavConfig()).toEqual(['shots', 'live', 'library', 'analytics']);
    expect(getBottomNavConfig()).toEqual(DEFAULT_MAIN_BAR);
  });

  it('reproduces the default set when the stored value is an empty array', () => {
    _store.set(STORAGE_KEY, JSON.stringify([]));
    expect(getBottomNavConfig()).toEqual(DEFAULT_MAIN_BAR);
  });

  it('reproduces the default set when the stored value is corrupted JSON', () => {
    _store.set(STORAGE_KEY, '{not valid json[');
    expect(getBottomNavConfig()).toEqual(DEFAULT_MAIN_BAR);
  });

  it('reproduces the default set when the stored value is valid JSON but not an array', () => {
    _store.set(STORAGE_KEY, JSON.stringify({ shots: true }));
    expect(getBottomNavConfig()).toEqual(DEFAULT_MAIN_BAR);
  });

  it('reproduces the default set when the stored array contains only unknown ids', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['frobnicate', 'wat']));
    expect(getBottomNavConfig()).toEqual(DEFAULT_MAIN_BAR);
  });

  it('parses a valid custom selection as-is (shots already first)', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['shots', 'maintenance', 'orders', 'settings']));
    expect(getBottomNavConfig()).toEqual(['shots', 'maintenance', 'orders', 'settings']);
  });

  it('drops unknown ids and duplicates while keeping the valid, deduped order', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['shots', 'bogus', 'library', 'library', 'analytics']));
    expect(getBottomNavConfig()).toEqual(['shots', 'library', 'analytics']);
  });

  it('shots is always present and first, even if the stored config omits it', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['maintenance', 'orders', 'settings']));
    expect(getBottomNavConfig()).toEqual(['shots', 'maintenance', 'orders', 'settings']);
  });

  it('shots is always forced to first, even if stored elsewhere in the array', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['library', 'shots', 'analytics']));
    expect(getBottomNavConfig()[0]).toBe('shots');
  });

  it('truncates a stored selection longer than 4 to MAX_MAIN_BAR, shots first', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['shots', 'live', 'library', 'analytics', 'dialin', 'maintenance']));
    const config = getBottomNavConfig();
    expect(config).toHaveLength(MAX_MAIN_BAR);
    expect(config).toEqual(['shots', 'live', 'library', 'analytics']);
  });
});

describe('setBottomNavConfig — same validation, persisted', () => {
  it('persists a valid selection and returns the normalized array', () => {
    const result = setBottomNavConfig(['shots', 'dialin', 'settings']);
    expect(result).toEqual(['shots', 'dialin', 'settings']);
    expect(getBottomNavConfig()).toEqual(['shots', 'dialin', 'settings']);
  });

  it('enforces max 4 even if the caller passes more', () => {
    const result = setBottomNavConfig(['shots', 'live', 'library', 'analytics', 'dialin']);
    expect(result).toHaveLength(MAX_MAIN_BAR);
  });

  it('forces shots to slot 1 even if the caller omits or misplaces it', () => {
    expect(setBottomNavConfig(['library', 'analytics'])[0]).toBe('shots');
    expect(setBottomNavConfig(['library', 'shots', 'analytics'])[0]).toBe('shots');
  });
});

describe('computeSettingsRows — max-4 enforcement + reorder boundaries (#443)', () => {
  it('disables every unselected checkbox once 4 are already selected', () => {
    const rows = computeSettingsRows(['shots', 'live', 'library', 'analytics']);
    const unselected = rows.filter(r => !r.isSelected);
    expect(unselected).toHaveLength(ALL_IDS.length - MAX_MAIN_BAR);
    expect(unselected.every(r => r.checkDisabled)).toBe(true);
  });

  it('leaves unselected checkboxes enabled when there is room', () => {
    const rows = computeSettingsRows(['shots', 'library']);
    const unselected = rows.filter(r => !r.isSelected);
    expect(unselected.every(r => r.checkDisabled)).toBe(false);
  });

  it('shots\' own checkbox is always disabled (mandatory, always slot 1)', () => {
    const rows = computeSettingsRows(['shots']);
    const shotsRow = rows.find(r => r.id === 'shots')!;
    expect(shotsRow.isSelected).toBe(true);
    expect(shotsRow.checkDisabled).toBe(true);
  });

  it('shots can never move up or down', () => {
    const rows = computeSettingsRows(['shots', 'live', 'library']);
    const shotsRow = rows.find(r => r.id === 'shots')!;
    expect(shotsRow.canMoveUp).toBe(false);
    expect(shotsRow.canMoveDown).toBe(false);
  });

  it('the first selected item after shots cannot move up (would swap into the shots slot)', () => {
    const rows = computeSettingsRows(['shots', 'live', 'library']);
    expect(rows.find(r => r.id === 'live')!.canMoveUp).toBe(false);
    expect(rows.find(r => r.id === 'live')!.canMoveDown).toBe(true);
  });

  it('the last selected item cannot move down', () => {
    const rows = computeSettingsRows(['shots', 'live', 'library']);
    expect(rows.find(r => r.id === 'library')!.canMoveDown).toBe(false);
    expect(rows.find(r => r.id === 'library')!.canMoveUp).toBe(true);
  });
});

// ── Minimal fake DOM for renderBottomNav()/status.js interaction tests ─────
// This repo has no jsdom/happy-dom dependency (vitest runs with
// environment: 'node') — build just enough of a DOM to support the
// createElement/appendChild/classList/style/setAttribute calls
// renderBottomNav() and status.ts's updatePowerButton() actually make,
// mirroring the "fake minimal document" convention already used in
// test/sidebar-month-toggle.test.ts and test/library-profile-editor.test.ts.
interface FakeClassList {
  _set: Set<string>;
  toggle(cls: string, force?: boolean): boolean;
  contains(cls: string): boolean;
}

interface FakeElement {
  className: string;
  style: Record<string, string>;
  dataset: Record<string, string>;
  _attrs: Record<string, string>;
  _listeners: Record<string, ((evt: unknown) => void)[]>;
  _children: FakeElement[];
  _id: string;
  _innerHTML: string;
  title?: string;
  textContent?: string;
  id: string;
  innerHTML: string;
  appendChild(child: FakeElement): FakeElement;
  contains(child: FakeElement): boolean;
  setAttribute(k: string, v: string): void;
  getAttribute(k: string): string;
  addEventListener(evt: string, fn: (evt: unknown) => void): void;
  click(): void;
  classList: FakeClassList;
}

// _attrs is a Record, so with noUncheckedIndexedAccess a looked-up key is
// possibly-undefined. This fake only reads keys the render path just wrote,
// so make a miss fail loudly instead of asserting.
function at<T>(rec: Record<string, T>, key: string): T {
  const v = rec[key];
  if (v === undefined) throw new Error(`fake element is missing ${key}`);
  return v;
}

function child(el: FakeElement | undefined, i: number): FakeElement {
  const v = el?._children[i];
  if (v === undefined) throw new Error(`fake element has no child ${i}`);
  return v;
}

function makeFakeDocument() {
  const registry = new Map<string, FakeElement>();
  function makeElement(): FakeElement {
    const el: FakeElement = {
      className: '',
      style: {},
      dataset: {},
      _attrs: {},
      _listeners: {},
      _children: [],
      _id: '',
      _innerHTML: '',
      set id(v: string) { this._id = v; registry.set(v, el); },
      get id() { return this._id; },
      set innerHTML(v: string) { this._innerHTML = v; },
      get innerHTML() { return this._innerHTML; },
      appendChild(child: FakeElement) { el._children.push(child); return child; },
      contains(child: FakeElement) { return el._children.includes(child); },
      setAttribute(k: string, v: string) { el._attrs[k] = v; },
      getAttribute(k: string) { return at(el._attrs, k); },
      addEventListener(evt: string, fn: (evt: unknown) => void) { (el._listeners[evt] ||= []).push(fn); },
      click() { (el._listeners.click || []).forEach(fn => fn({})); },
      classList: {
        _set: new Set<string>(),
        toggle(cls: string, force?: boolean) {
          const on = force === undefined ? !this._set.has(cls) : !!force;
          if (on) this._set.add(cls); else this._set.delete(cls);
          return on;
        },
        contains(cls: string) { return this._set.has(cls); },
      },
    };
    return el;
  }
  return {
    _registry: registry,
    createElement: makeElement,
    getElementById: (id: string): FakeElement => registry.get(id)!,
    _preRegister(id: string) {
      const el = makeElement();
      el.id = id;
      return el;
    },
  };
}

describe('renderBottomNav — renders exactly the configured set (#443)', () => {
  let doc: ReturnType<typeof makeFakeDocument>;

  beforeEach(() => {
    doc = makeFakeDocument();
    doc._preRegister('bottom-nav');
    doc._preRegister('moreSheet');
    g.document = doc;
  });

  it('an unusual combination (shots, maintenance, orders, settings) puts exactly those in the bar and the rest in Mehr', () => {
    setBottomNavConfig(['shots', 'maintenance', 'orders', 'settings']);
    renderBottomNav();

    const bar = doc.getElementById('bottom-nav');
    const barIds = bar._children.map(c => c.id);
    // bnMore is always appended after the configured main-bar items.
    expect(barIds).toEqual(['bnShots', 'bnMaintenance', 'bnOrders', 'bnSettings', 'bnMore']);

    const sheet = doc.getElementById('moreSheet');
    const sheetIds = sheet._children.map(c => c.id);
    expect(sheetIds).toEqual(['bnLive', 'bnLibrary', 'bnAnalytics', 'bnDialin', 'bnAchievements']);
  });

  it('the default (untouched) config still produces today\'s exact bar/sheet split', () => {
    renderBottomNav();
    const barIds = doc.getElementById('bottom-nav')._children.map(c => c.id);
    const sheetIds = doc.getElementById('moreSheet')._children.map(c => c.id);
    expect(barIds).toEqual(['bnShots', 'bnLive', 'bnLibrary', 'bnAnalytics', 'bnMore']);
    expect(sheetIds).toEqual(['bnDialin', 'bnMaintenance', 'bnAchievements', 'bnOrders', 'bnSettings']);
  });
});

describe('renderBottomNav — a rebuild keeps what status.ts showed', () => {
  it('Live stays visible and Orders stays hidden until the next status', () => {
    const doc = makeFakeDocument();
    doc._preRegister('bottom-nav');
    doc._preRegister('moreSheet');
    g.document = doc;
    renderBottomNav();
    doc.getElementById('bnLive').style.display = '';
    setBottomNavConfig(['shots', 'orders', 'live']);

    renderBottomNav();

    expect(doc.getElementById('bnLive').style.display).toBe('');
    expect(doc.getElementById('bnOrders').style.display).toBe('none');
  });
});

describe('applyBottomNavActiveState — bnMore highlights by DOM containment, not a static mode list (#443)', () => {
  let doc: ReturnType<typeof makeFakeDocument>;

  beforeEach(() => {
    doc = makeFakeDocument();
    doc._preRegister('bottom-nav');
    doc._preRegister('moreSheet');
    g.document = doc;
  });

  it('a mode whose id is placed in the main bar (not the sheet) gets its own .active pill, and bnMore stays inactive', () => {
    // Regression (peer review on PR #444): mode.ts used to hardcode "if mode
    // is dialin/maintenance/orders/settings, highlight bnMore" — which broke
    // as soon as one of those could render in the main bar instead of the
    // sheet, since bnMore would light up while the actual clicked button
    // (bnMaintenance here) got no active pill at all.
    setBottomNavConfig(['shots', 'maintenance', 'orders', 'settings']);
    renderBottomNav();
    S.currentMode = 'maintenance';

    applyBottomNavActiveState('maintenance');

    expect(doc.getElementById('bnMaintenance').classList.contains('active')).toBe(true);
    expect(doc.getElementById('bnMore').classList.contains('active')).toBe(false);
  });

  it('the same mode still highlights bnMore when its id lives in the sheet (default config) — regression check', () => {
    // Default config: maintenance stays in #moreSheet, exactly like before
    // #443. bnMaintenance itself still gets the direct mode-name match (it's
    // harmless there since the sheet is closed right after a click), but the
    // regression this guards is bnMore correctly lighting up too — that's
    // what a user actually sees on the closed bottom nav.
    renderBottomNav();
    S.currentMode = 'maintenance';

    applyBottomNavActiveState('maintenance');

    expect(doc.getElementById('bnMaintenance').classList.contains('active')).toBe(true);
    expect(doc.getElementById('bnMore').classList.contains('active')).toBe(true);
  });
});

describe('capability gate stays authoritative over the user\'s selection (#443)', () => {
  let doc: ReturnType<typeof makeFakeDocument>;

  beforeEach(() => {
    doc = makeFakeDocument();
    doc._preRegister('bottom-nav');
    doc._preRegister('moreSheet');
    // Desktop topbar's own Live control — updatePowerButton() touches it
    // unconditionally; unrelated to this test but must exist or it throws.
    doc._preRegister('btnLive');
    doc._preRegister('powerBtn');
    g.document = doc;
  });

  it('putting "live" in the main bar does not show it while the machine is off', () => {
    setBottomNavConfig(['shots', 'live', 'library', 'analytics']);
    renderBottomNav();
    const bnLive = doc.getElementById('bnLive');
    // Rendered hidden-by-default, same as the old static markup, until a
    // capability check says otherwise.
    expect(bnLive.style.display).toBe('none');

    updatePowerButton({ configured: true, state: false }); // machine off
    expect(bnLive.style.display).toBe('none');
  });

  it('the same bnLive node is shown once the machine turns on, with no bottom-nav re-render needed', () => {
    setBottomNavConfig(['shots', 'live', 'library', 'analytics']);
    renderBottomNav();
    const bnLive = doc.getElementById('bnLive');

    updatePowerButton({ configured: true, state: false });
    expect(bnLive.style.display).toBe('none');

    // status.ts's own poll re-invokes updatePowerButton() on the *existing*
    // DOM node — no call to renderBottomNav() here, mirroring how the app
    // actually reacts to a ~30s status poll tick.
    updatePowerButton({ configured: true, state: true });
    expect(bnLive.style.display).toBe('');
  });

  it('"live" placed in the Mehr sheet (not the main bar) is gated identically — same id, different container', () => {
    setBottomNavConfig(['shots', 'maintenance', 'orders', 'settings']); // live falls into Mehr
    renderBottomNav();
    const bnLive = doc.getElementById('bnLive');
    expect(doc.getElementById('moreSheet')._children).toContain(bnLive);

    updatePowerButton({ configured: true, state: false });
    expect(bnLive.style.display).toBe('none');
    updatePowerButton({ configured: true, state: true });
    expect(bnLive.style.display).toBe('');
  });
});

describe('renderBottomNavSettings — accessible names name the destination (#2286)', () => {
  let doc: ReturnType<typeof makeFakeDocument>;
  let prevLang: string;

  beforeEach(() => {
    doc = makeFakeDocument();
    doc._preRegister('bottomNavConfigList');
    g.document = doc;
    prevLang = S.currentLang;
    S.currentLang = 'en';
  });

  afterEach(() => {
    S.currentLang = prevLang;
  });

  function textOf(el: FakeElement, field: 'textContent' | 'title'): string {
    const v = el[field];
    if (v === undefined) throw new Error(`fake element has no ${field}`);
    return v;
  }

  function readRows() {
    renderBottomNavSettings();
    return doc.getElementById('bottomNavConfigList')._children.map(row => {
      const label = child(row, 0);
      const reorder = child(row, 1);
      return {
        name: textOf(child(label, 1), 'textContent'),
        title: textOf(label, 'title'),
        check: child(child(label, 0), 0).getAttribute('aria-label'),
        up: child(reorder, 0).getAttribute('aria-label'),
        down: child(reorder, 1).getAttribute('aria-label'),
      };
    });
  }

  it('every switch and arrow names its destination', () => {
    const rows = readRows();
    // One row per destination, in the default config and in English.
    expect(rows.length).toBe(ALL_IDS.length);
    for (const row of rows) {
      expect(row.name).toBeTruthy();
      expect(row.check).toBe(`Show ${row.name} in the bar`);
      expect(row.title).toBe(`Show ${row.name} in the bar`);
      expect(row.up).toBe(`Move ${row.name} up`);
      expect(row.down).toBe(`Move ${row.name} down`);
    }
  });

  it('no two switches share an accessible name', () => {
    const rows = readRows();
    for (const field of ['check', 'up', 'down'] as const) {
      expect(new Set(rows.map(r => r[field])).size).toBe(rows.length);
    }
  });

  it('German names the destination too', () => {
    S.currentLang = 'de';
    for (const row of readRows()) {
      expect(row.check).toBe(`${row.name} in der Leiste zeigen`);
      expect(row.up).toBe(`${row.name} nach oben verschieben`);
      expect(row.down).toBe(`${row.name} nach unten verschieben`);
    }
  });
});

// #2285: the server decides whether orders exist (S.ordersFeature from
// /api/status); the nav editor and the main bar do not offer it while off.
describe('orders feature off (#2285)', () => {
  afterEach(() => { S.ordersFeature = null; });

  it('the nav editor does not offer orders while the orders feature is off', () => {
    S.ordersFeature = false;
    expect(computeSettingsRows(['shots']).map(r => r.id)).not.toContain('orders');
  });

  it('a stored orders slot does not count against the four main-bar slots while the feature is off', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['shots', 'orders', 'library', 'analytics']));
    S.ordersFeature = false;
    expect(getBottomNavConfig()).toEqual(['shots', 'library', 'analytics']);
    const rows = computeSettingsRows();
    expect(rows.map(r => r.id)).not.toContain('orders');
    expect(rows.find(r => r.id === 'dialin')?.checkDisabled).toBe(false);
  });

  it('orders stays offered while the feature is on or not known yet', () => {
    _store.set(STORAGE_KEY, JSON.stringify(['shots', 'orders']));
    expect(getBottomNavConfig()).toEqual(['shots', 'orders']);
    S.ordersFeature = true;
    expect(computeSettingsRows().map(r => r.id)).toContain('orders');
  });
});
