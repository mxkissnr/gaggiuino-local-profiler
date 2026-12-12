// #1835 part B: the Settings → "Bean freshness" card. The windows the card
// shows and the built-in sets it resets to come from GET
// /api/library/freshness; a window set is saved through PUT
// /api/library/freshness (#2417), whose rule lives only in Go: the stub below
// stores what it gets or refuses with the code a test sets. The low-stock
// grams still go through setUiPref(), so those assertions look at the
// localStorage cache the store writes synchronously.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
const store = new Map<string, string>();
g.localStorage = {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => { store.set(k, v); },
  removeItem: (k: string) => { store.delete(k); },
};
g.navigator ??= { language: 'en-US' };
g.window ??= {};

// setUiPref() debounces its PUT; a stub that always answers ok keeps that
// background flush from rejecting.
globalThis.fetch = () =>
  Promise.resolve({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);

interface Windows { degasUntil: number; peakFrom: number; peakUntil: number; fadingUntil: number }
const GLOBAL_DEFAULTS: Windows = { degasUntil: 4, peakFrom: 7, peakUntil: 21, fadingUntil: 35 };
const LEVEL_DEFAULTS: Record<string, Windows> = {
  'light':        { degasUntil: 14, peakFrom: 21, peakUntil: 45, fadingUntil: 70 },
  'medium-light': { degasUntil: 10, peakFrom: 17, peakUntil: 38, fadingUntil: 58 },
  'medium':       { degasUntil: 8,  peakFrom: 13, peakUntil: 30, fadingUntil: 48 },
  'medium-dark':  { degasUntil: 6,  peakFrom: 10, peakUntil: 24, fadingUntil: 38 },
  'dark':         { degasUntil: 5,  peakFrom: 8,  peakUntil: 18, fadingUntil: 30 },
};

// The server's answer: the scope's applied set (`served`, else its built-in
// set) and the built-in set; null when the request fails.
interface FakeServer {
  served: Record<string, Windows>;
  down: boolean;
  levels: (string | null | undefined)[];
  saves: Record<string, unknown>[];
  resets: (string | null)[];
  refuse: string;
}
const server = vi.hoisted((): FakeServer => ({ served: {}, down: false, levels: [], saves: [], resets: [], refuse: '' }));
vi.mock('../public-src/api/library.js', () => ({
  saveFreshness: async (body: Record<string, unknown>) => {
    server.saves.push(body);
    if (server.down) throw new Error('HTTP 503');
    if (server.refuse) {
      // Imported here so the error comes from the module instance the card,
      // reloaded per test through vi.resetModules(), checks against.
      const { ApiError } = await import('../public-src/api/fetch.js');
      throw new ApiError('invalid freshness windows', server.refuse);
    }
    const level = typeof body.level === 'string' ? body.level : '';
    const { degasUntil, peakFrom, peakUntil, fadingUntil } = body as unknown as Windows;
    const windows = { degasUntil, peakFrom, peakUntil, fadingUntil };
    server.served[level] = windows;
    const defaults = level ? LEVEL_DEFAULTS[level]! : GLOBAL_DEFAULTS;
    return { state: null, windows, defaults, source: level ? 'level' : 'global', level: level || null };
  },
  getFreshness: (q: { level?: string | null }) => {
    server.levels.push(q.level);
    if (server.down) return Promise.resolve(null);
    const level = q.level ?? '';
    const defaults = level ? LEVEL_DEFAULTS[level]! : GLOBAL_DEFAULTS;
    return Promise.resolve({
      state: null, windows: server.served[level] ?? defaults, defaults,
      source: level ? 'level' : 'global', level: level || null,
    });
  },
  resetFreshness: (level: string | null) => {
    server.resets.push(level);
    if (server.down) return Promise.reject(new Error('HTTP 503'));
    const l = level ?? '';
    delete server.served[l];
    const defaults = l ? LEVEL_DEFAULTS[l]! : GLOBAL_DEFAULTS;
    return Promise.resolve({
      state: null, windows: defaults, defaults,
      source: l ? 'level' : 'global', level: l || null,
    });
  },
}));

// #2455: the card closes its settings dialog after a save or reset.
const sheet = vi.hoisted(() => ({ closes: 0 }));
vi.mock('../public-src/components/detail-sheet.js', () => ({
  requestCloseDetailSheet: () => { sheet.closes++; },
}));

// Lets the stubbed request and the card's await chain settle.
const settle = () => new Promise<void>(resolve => setImmediate(resolve));

interface FakeInput { value: string }

// The inputs carry what markFieldInvalid() touches (#2417).
function makeFakeDocument() {
  type FakeEl = FakeInput & { textContent: string; innerHTML: string; style: Record<string, string>; attrs: Record<string, string> };
  const els = new Map<string, FakeEl>();
  const make = () => {
    const attrs: Record<string, string> = {};
    return {
      value: '', textContent: '', innerHTML: '', style: {} as Record<string, string>, attrs,
      setAttribute: (k: string, v: string) => { attrs[k] = v; },
      removeAttribute: (k: string) => { delete attrs[k]; },
      focus: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
    };
  };
  return {
    getElementById(id: string) {
      if (!els.has(id)) els.set(id, make());
      return els.get(id)!;
    },
  };
}

// ui-prefs.ts seeds its in-memory copy from localStorage at module load, so
// the store has to be seeded BEFORE the module graph is imported. Each test
// gets a fresh module instance through vi.resetModules().
type CardModule = typeof import('../public-src/components/bean-freshness-settings.js');
async function loadCard(): Promise<CardModule> {
  vi.resetModules();
  return await import('../public-src/components/bean-freshness-settings.js');
}

const IDS = ['bfDegasUntil', 'bfPeakFrom', 'bfPeakUntil', 'bfFadingUntil', 'bfLowStock'] as const;

function cachedPrefs(): Record<string, unknown> {
  return JSON.parse(store.get('glp_ui_prefs') ?? '{}') as Record<string, unknown>;
}

function shownValues(doc: ReturnType<typeof makeFakeDocument>): string[] {
  return IDS.map(id => doc.getElementById(id).value);
}

beforeEach(() => {
  store.clear();
  server.served = {};
  server.down = false;
  server.levels = [];
  server.saves = [];
  server.resets = [];
  server.refuse = '';
  // state/index.ts resolves S.currentLang from here at module load; pin it so
  // the error-message assertion below does not depend on the host locale.
  store.set('glp_lang', 'en');
  g.document = makeFakeDocument();
  // Saving flips the button to "Saved" and schedules the flip back; keeping
  // that timer fake stops it firing after the suite has torn its DOM down.
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
});

afterEach(() => {
  // Drops the pending button/queue timers instead of running them: the store's
  // debounced PUT has nothing to assert here and would only race the teardown.
  vi.useRealTimers();
});

describe('bean freshness settings card (#1835)', () => {
  it('pre-fills the fields from the windows the server applies and the stored threshold', async () => {
    store.set('glp_ui_prefs', JSON.stringify({ bean_low_stock_g: 250 }));
    server.served[''] = { degasUntil: 2, peakFrom: 5, peakUntil: 14, fadingUntil: 28 };
    const card = await loadCard();
    await card.renderBeanFreshnessSettings();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    expect(server.levels).toEqual([null]);
    expect(shownValues(doc)).toEqual(['2', '5', '14', '28', '250']);
    expect(await card.loadBeanFreshness()).toEqual({
      current: { degasUntil: 2, peakFrom: 5, peakUntil: 14, fadingUntil: 28, lowStockG: 250 },
      defaults: { ...GLOBAL_DEFAULTS, lowStockG: 100 },
    });
  });

  it('falls back to the defaults when nothing is stored', async () => {
    const card = await loadCard();
    await card.renderBeanFreshnessSettings();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    expect(shownValues(doc)).toEqual(['4', '7', '21', '35', '100']);
  });

  it('leaves the fields alone when the server does not answer', async () => {
    server.down = true;
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    await card.renderBeanFreshnessSettings();
    expect(shownValues(doc)).toEqual(['', '', '', '', '']);
    expect(await card.loadBeanFreshness()).toBeNull();
  });

  function fill(doc: ReturnType<typeof makeFakeDocument>, values: string[]): void {
    IDS.forEach((id, i) => { doc.getElementById(id).value = values[i] ?? ''; });
  }

  it('saves a valid set through the server and the grams into the ui-prefs store (#2417)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    fill(doc, ['3', '6', '18', '30', '120']);
    card.saveBeanFreshnessSettings();
    await settle();

    expect(server.saves).toEqual([{ level: null, degasUntil: 3, peakFrom: 6, peakUntil: 18, fadingUntil: 30 }]);
    const prefs = cachedPrefs();
    expect(prefs.bean_freshness).toBeUndefined();
    expect(prefs.bean_low_stock_g).toBe(120);
    expect(shownValues(doc)).toEqual(['3', '6', '18', '30', '120']);
    expect(doc.getElementById('bfError').style.display).toBe('none');
  });

  it('a save or reset closes the settings dialog, a refused save keeps it (#2455)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    (doc.getElementById('beanFreshnessCard') as unknown as { closest: (s: string) => unknown }).closest =
      (sel: string) => (sel === '.lib-sheet' ? {} : null);
    sheet.closes = 0;

    fill(doc, ['4', '21', '21', '40', '100']);
    card.saveBeanFreshnessSettings();
    await settle();
    expect(sheet.closes).toBe(0);

    fill(doc, ['4', '8', '21', '35', '100']);
    card.saveBeanFreshnessSettings();
    await settle();
    expect(sheet.closes).toBe(1);

    card.resetBeanFreshnessSettings();
    await settle();
    expect(sheet.closes).toBe(2);
  });

  it('checks the order before saving and sends nothing (#2448)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    server.saves = [];
    fill(doc, ['4', '21', '21', '40', '100']);
    card.saveBeanFreshnessSettings();
    await settle();

    expect(server.saves).toEqual([]);
    expect(doc.getElementById('bfError').style.display).toBe('');
    expect(doc.getElementById('bfError').textContent).toContain('ascend');
    expect(doc.getElementById('bfPeakUntil').attrs['aria-invalid']).toBe('true');
    expect(doc.getElementById('bfPeakFrom').attrs['aria-invalid']).toBeUndefined();
    expect(cachedPrefs().bean_low_stock_g).toBeUndefined();
  });

  it('marks the field the server names and shows its message (#2417)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    fill(doc, ['4', '7', '21', '35', '100']);
    server.refuse = 'peak_until_order';
    card.saveBeanFreshnessSettings();
    await settle();
    expect(doc.getElementById('bfError').textContent).toContain('ascend');
    expect(doc.getElementById('bfPeakUntil').attrs['aria-invalid']).toBe('true');

    server.refuse = 'degas_until_range';
    card.saveBeanFreshnessSettings();
    await settle();
    expect(doc.getElementById('bfError').textContent).toContain('whole days');
    expect(doc.getElementById('bfDegasUntil').attrs['aria-invalid']).toBe('true');
    expect(doc.getElementById('bfPeakUntil').attrs['aria-invalid']).toBeUndefined();
  });

  it('checks unreadable days and the grams before saving (#2448)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    server.saves = [];
    fill(doc, ['4.5', '', '21', '35', '100']);
    card.saveBeanFreshnessSettings();
    await settle();
    expect(server.saves).toEqual([]);
    expect(doc.getElementById('bfError').textContent).toContain('whole days');
    expect(doc.getElementById('bfDegasUntil').attrs['aria-invalid']).toBe('true');

    for (const grams of ['0', '5001', '2.5']) {
      server.saves = [];
      fill(doc, ['4', '7', '21', '35', grams]);
      card.saveBeanFreshnessSettings();
      await settle();
      expect(server.saves).toEqual([]);
      expect(doc.getElementById('bfError').textContent).toContain('grams');
      expect(doc.getElementById('bfLowStock').attrs['aria-invalid']).toBe('true');
    }
  });

  it('resets to the built-in windows and threshold', async () => {
    store.set('glp_ui_prefs', JSON.stringify({
      bean_freshness: { degasUntil: 2, peakFrom: 5, peakUntil: 14, fadingUntil: 28 },
      bean_low_stock_g: 250,
    }));
    const card = await loadCard();
    card.resetBeanFreshnessSettings();
    await settle();

    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    expect(server.resets).toEqual([null]);
    expect(server.saves).toEqual([]);
    expect(shownValues(doc)).toEqual(['4', '7', '21', '35', '100']);
    expect(cachedPrefs().bean_low_stock_g ?? null).toBeNull();
  });

  it('shows an error and keeps the fields when the reset fails (#2427)', async () => {
    server.served[''] = { degasUntil: 2, peakFrom: 5, peakUntil: 14, fadingUntil: 28 };
    const card = await loadCard();
    const { t } = await import('../public-src/i18n.js');
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    await card.renderBeanFreshnessSettings();
    server.down = true;
    card.resetBeanFreshnessSettings();
    await settle();

    expect(server.resets).toEqual([null]);
    expect(doc.getElementById('bfError').textContent).toBe(t('autosave_failed'));
    expect(doc.getElementById('bfError').style.display).toBe('');
    expect(shownValues(doc)).toEqual(['2', '5', '14', '28', '100']);
    expect(server.served).toEqual({ '': { degasUntil: 2, peakFrom: 5, peakUntil: 14, fadingUntil: 28 } });
  });

  it('reloads the library once the saved windows reached the server (#2388)', async () => {
    const loadLibrary = vi.fn();
    (g.window as Record<string, unknown>).loadLibrary = loadLibrary;
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfDegasUntil').value = '3';
    doc.getElementById('bfPeakFrom').value = '6';
    doc.getElementById('bfPeakUntil').value = '18';
    doc.getElementById('bfFadingUntil').value = '30';
    doc.getElementById('bfLowStock').value = '120';
    card.saveBeanFreshnessSettings();

    await vi.waitFor(() => { expect(loadLibrary).toHaveBeenCalledTimes(1); });
    delete (g.window as Record<string, unknown>).loadLibrary;
  });

  it('reloads the library after a reset, too (#2388)', async () => {
    const loadLibrary = vi.fn();
    (g.window as Record<string, unknown>).loadLibrary = loadLibrary;
    const card = await loadCard();
    card.resetBeanFreshnessSettings();

    await vi.waitFor(() => { expect(loadLibrary).toHaveBeenCalledTimes(1); });
    delete (g.window as Record<string, unknown>).loadLibrary;
  });

  it('does not reload the library while the save has not reached the server (#2388)', async () => {
    const loadLibrary = vi.fn();
    (g.window as Record<string, unknown>).loadLibrary = loadLibrary;
    server.down = true;
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfDegasUntil').value = '3';
    doc.getElementById('bfPeakFrom').value = '6';
    doc.getElementById('bfPeakUntil').value = '18';
    doc.getElementById('bfFadingUntil').value = '30';
    doc.getElementById('bfLowStock').value = '120';
    card.saveBeanFreshnessSettings();
    await settle();

    expect(loadLibrary).not.toHaveBeenCalled();
    // #2417: the save failed as a whole, so the card says so and keeps the grams.
    expect(doc.getElementById('bfError').textContent).toBe('Not saved');
    expect(cachedPrefs().bean_low_stock_g).toBeUndefined();
    delete (g.window as Record<string, unknown>).loadLibrary;
  });

  it('does nothing when the card is not in the page', async () => {
    g.document = { getElementById: () => undefined };
    const card = await loadCard();
    expect(() => card.renderBeanFreshnessSettings()).not.toThrow();
  });

  // #2388: the Settings row reads the fields right after the reload, so the
  // render has to resolve once the server's set is in them — otherwise the row
  // keeps showing whatever the user typed and did not save.
  it('resolves only after the server\'s set replaced the fields', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfPeakFrom').value = '9';
    doc.getElementById('bfPeakUntil').value = '30';

    await card.renderBeanFreshnessSettings();

    expect(shownValues(doc)).toEqual(['4', '7', '21', '35', '100']);
  });
});

// #1977: the card's scope picker decides which flat ui-prefs key the four day
// fields edit, so a global set and a per-level set never overwrite each other.
describe('bean freshness settings card per roast level (#1977)', () => {
  it('pre-fills the fields from the selected level\'s own set', async () => {
    store.set('glp_ui_prefs', JSON.stringify({ bean_low_stock_g: 150 }));
    server.served.light = { degasUntil: 6, peakFrom: 12, peakUntil: 30, fadingUntil: 50 };
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfLevel').value = 'light';
    card.refreshBeanFreshnessScope();
    await settle();
    expect(server.levels).toEqual(['light']);
    expect(shownValues(doc)).toEqual(['6', '12', '30', '50', '150']);
  });

  it('falls back to the level\'s built-in suggestion when it has no saved set', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfLevel').value = 'dark';
    card.refreshBeanFreshnessScope();
    await settle();
    // dark defaults: 5 / 8 / 18 / 30
    expect(shownValues(doc)).toEqual(['5', '8', '18', '30', '100']);
  });

  it('saves a per-level set with its level, leaving the global set alone (#2417)', async () => {
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfLevel').value = 'medium-dark';
    doc.getElementById('bfDegasUntil').value = '2';
    doc.getElementById('bfPeakFrom').value = '5';
    doc.getElementById('bfPeakUntil').value = '12';
    doc.getElementById('bfFadingUntil').value = '20';
    doc.getElementById('bfLowStock').value = '100';
    card.saveBeanFreshnessSettings();
    await settle();

    expect(server.saves).toEqual([{ level: 'medium-dark', degasUntil: 2, peakFrom: 5, peakUntil: 12, fadingUntil: 20 }]);
    expect(server.served['']).toBeUndefined();
  });

  it('resets only the selected level to its built-in suggestion', async () => {
    server.served.medium = { degasUntil: 1, peakFrom: 2, peakUntil: 3, fadingUntil: 4 };
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfLevel').value = 'medium';
    card.resetBeanFreshnessSettings();
    await settle();

    expect(server.resets.at(-1)).toBe('medium');
    expect(server.served.medium).toBeUndefined();
    expect(server.saves).toEqual([]);
  });

  it('keeps the global low-stock grams out of a level scope', async () => {
    store.set('glp_ui_prefs', JSON.stringify({ bean_low_stock_g: 250 }));
    const card = await loadCard();
    const doc = g.document as ReturnType<typeof makeFakeDocument>;
    doc.getElementById('bfLevel').value = 'dark';
    card.refreshBeanFreshnessScope();
    await settle();
    // The grams row belongs to the global set only, so it is hidden here and
    // the field still shows the user's global value underneath.
    expect(doc.getElementById('bfLowStockRow').style.display).toBe('none');
    expect(shownValues(doc)[4]).toBe('250');

    card.saveBeanFreshnessSettings();
    await settle();
    expect(cachedPrefs().bean_low_stock_g).toBe(250);

    // A level reset removes the level's stored set without touching the grams.
    card.resetBeanFreshnessSettings();
    await settle();
    expect(server.resets.at(-1)).toBe('dark');
    expect(cachedPrefs().bean_low_stock_g).toBe(250);

    doc.getElementById('bfLevel').value = '';
    card.refreshBeanFreshnessScope();
    expect(doc.getElementById('bfLowStockRow').style.display).toBe('');
  });

  // #2417: the ui-prefs key (bean_freshness, bean_freshness_<level>) is chosen
  // in Go now, so the card builds no freshnessPrefKey; slice 1's route test
  // covers the Go side. This guards against a TS key creeping back in.
  it('maps a scope to its flat ui-prefs key', async () => {
    const card = await loadCard() as unknown as Record<string, unknown>;
    expect('freshnessPrefKey' in card).toBe(false);
  });
});
