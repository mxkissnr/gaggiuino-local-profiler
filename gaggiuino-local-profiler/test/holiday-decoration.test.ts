// #2532: the holiday decoration layer, its date window and its styles.
// No jsdom in this repo: a small fake document (getElementById, createElement,
// body.appendChild) and a Map-backed localStorage, as the MCP settings card
// test does; the module is loaded fresh per case where the one-sleigh-per-
// app-start flag matters.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import postcss, { type Rule } from 'postcss';

vi.mock('../public-src/machine-icon.js', () => ({
  machineIconAnimatedSvg: () => '',
  setMachineIconMode: () => {},
  updateMachineIconBrewReadout: () => {},
  resolveMachineIconState: () => ({ mode: 'hot', heatFraction: 1 }),
  MACHINE_ICON_LIVE_CLASS: 'machine-icon-live',
}));

const here = dirname(fileURLToPath(import.meta.url));
const CSS_PATH = join(here, '..', 'public-src', 'style.css');
const CSS = readFileSync(CSS_PATH, 'utf-8');
const TOKENS_PATH = join(here, '..', 'public-src', 'tokens.css');
const TOKENS = readFileSync(TOKENS_PATH, 'utf-8');

const g = globalThis as unknown as Record<string, unknown>;
g.navigator ??= { language: 'en-US' };

class FakeElement {
  id = '';
  className = '';
  textContent = '';
  checked = false;
  style: Record<string, string> = {};
  attrs: Record<string, string> = {};
  children: FakeElement[] = [];
  removed = false;
  parent: FakeElement | null = null;
  sleigh: FakeElement | null = null;
  private listeners = new Map<string, Array<() => void>>();
  private html = '';

  get innerHTML(): string { return this.html; }
  set innerHTML(value: string) {
    this.html = value;
    if (value.includes('holiday-sleigh')) {
      const sleigh = new FakeElement();
      sleigh.className = 'holiday-sleigh';
      this.sleigh = sleigh;
    } else {
      this.sleigh = null;
    }
  }

  get classList() {
    const tokens = (): string[] => this.className.split(/\s+/).filter(Boolean);
    return {
      add: (...names: string[]) => {
        const set = new Set(tokens());
        for (const name of names) set.add(name);
        this.className = [...set].join(' ');
      },
      remove: (...names: string[]) => {
        const set = new Set(tokens());
        for (const name of names) set.delete(name);
        this.className = [...set].join(' ');
      },
      contains: (name: string) => tokens().includes(name),
    };
  }

  setAttribute(name: string, value: string): void { this.attrs[name] = String(value); }
  getAttribute(name: string): string | null { return this.attrs[name] ?? null; }

  addEventListener(type: string, fn: () => void): void {
    const list = this.listeners.get(type) ?? [];
    list.push(fn);
    this.listeners.set(type, list);
  }

  dispatch(type: string): void {
    for (const fn of this.listeners.get(type) ?? []) fn();
  }

  appendChild(child: FakeElement): FakeElement {
    child.parent = this;
    this.children.push(child);
    return child;
  }

  append(child: FakeElement): void { this.appendChild(child); }

  remove(): void {
    this.removed = true;
    if (this.parent) this.parent.children = this.parent.children.filter((c) => c !== this);
  }

  querySelector(sel: string): FakeElement | null {
    if (sel === '.holiday-sleigh') return this.sleigh;
    return null;
  }
}

interface FakeDocument {
  body: FakeElement;
  getElementById(id: string): FakeElement | null;
  createElement(tag: string): FakeElement;
}

let extras: Map<string, FakeElement>;
let body: FakeElement;
let store: Map<string, string>;
let fakeDoc: FakeDocument;

function installGlobals(): void {
  extras = new Map();
  body = new FakeElement();
  store = new Map();
  fakeDoc = {
    body,
    getElementById: (id: string): FakeElement | null => {
      if (extras.has(id)) return extras.get(id) ?? null;
      return body.children.find((c) => c.id === id) ?? null;
    },
    createElement: (_tag: string): FakeElement => new FakeElement(),
  };
  g.document = fakeDoc;
  g.localStorage = mapStorage();
}

function mapStorage(): Record<string, unknown> {
  return {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => { store.set(k, String(v)); },
    removeItem: (k: string) => { store.delete(k); },
  };
}

function layers(): FakeElement[] {
  return body.children.filter((c) => c.id === 'holidayLayer');
}

async function loadModule(): Promise<typeof import('../public-src/components/holiday-decoration.js')> {
  vi.resetModules();
  return import('../public-src/components/holiday-decoration.js');
}

beforeEach(() => {
  installGlobals();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('holiday decoration', () => {
  it('is in season from 1 December to 6 January', async () => {
    const { isHolidaySeason } = await loadModule();
    expect(isHolidaySeason(new Date(2026, 10, 30, 23, 59))).toBe(false);
    expect(isHolidaySeason(new Date(2026, 11, 1, 0, 0))).toBe(true);
    expect(isHolidaySeason(new Date(2026, 11, 31, 23, 59))).toBe(true);
    expect(isHolidaySeason(new Date(2027, 0, 1))).toBe(true);
    expect(isHolidaySeason(new Date(2027, 0, 6, 23, 59))).toBe(true);
    expect(isHolidaySeason(new Date(2027, 0, 7, 0, 0))).toBe(false);
    expect(isHolidaySeason(new Date(2027, 6, 1))).toBe(false);
  });

  it('adds one aria-hidden layer in season', async () => {
    const { renderHolidayDecoration } = await loadModule();
    const dec24 = new Date(2026, 11, 24, 12, 0);
    renderHolidayDecoration(dec24);
    renderHolidayDecoration(dec24);
    const found = layers();
    expect(found).toHaveLength(1);
    const layer = found[0];
    expect(layer?.getAttribute('aria-hidden')).toBe('true');
    expect(layer?.innerHTML).toContain('holiday-snow');
    expect(layer?.innerHTML).toContain('holiday-figures');
  });

  it('a train runs between two tunnels', async () => {
    const { renderHolidayDecoration } = await loadModule();
    renderHolidayDecoration(new Date(2026, 11, 24, 12, 0));
    const layer = layers()[0];
    const markup = layer?.innerHTML ?? '';
    const tracks = [...markup.matchAll(/<div class="holiday-track">/g)];
    expect(tracks).toHaveLength(1);
    const tunnels = [...markup.matchAll(/<div class="holiday-tunnel( holiday-tunnel--end)?">/g)];
    expect(tunnels).toHaveLength(2);
    expect(tunnels.filter((m) => m[1] === ' holiday-tunnel--end')).toHaveLength(1);
    const trackAt = tracks[0]?.index ?? -1;
    expect(trackAt).toBeGreaterThan(Math.max(...tunnels.map((m) => m.index ?? -1)));
    const trackEnd = markup.indexOf('</div>', trackAt);
    expect(markup.slice(trackAt, trackEnd)).toContain('class="holiday-train"');
    expect(markup.match(/class="holiday-train"/g)).toHaveLength(1);
  });

  it('adds nothing outside the season', async () => {
    const { renderHolidayDecoration } = await loadModule();
    renderHolidayDecoration(new Date(2026, 11, 24));
    expect(layers()).toHaveLength(1);
    renderHolidayDecoration(new Date(2026, 6, 1));
    expect(layers()).toHaveLength(0);
  });

  it('adds nothing when switched off on this device', async () => {
    store.set('glp_holiday_decoration', 'off');
    const { renderHolidayDecoration } = await loadModule();
    renderHolidayDecoration(new Date(2026, 11, 24));
    expect(layers()).toHaveLength(0);
  });

  it('the switch applies at once and is remembered', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 11, 24, 12, 0));
    const checkbox = new FakeElement();
    checkbox.checked = false;
    extras.set('holidayDecorationToggle', checkbox);
    const { wireHolidayDecoration } = await loadModule();

    wireHolidayDecoration();
    expect(checkbox.checked).toBe(true);
    expect(layers()).toHaveLength(1);

    checkbox.checked = false;
    checkbox.dispatch('change');
    expect(store.get('glp_holiday_decoration')).toBe('off');
    expect(layers()).toHaveLength(0);

    checkbox.checked = true;
    checkbox.dispatch('change');
    expect(store.get('glp_holiday_decoration')).toBe('on');
    expect(layers()).toHaveLength(1);
  });

  it('the sleigh flies once per app start', async () => {
    const { renderHolidayDecoration } = await loadModule();
    const dec24 = new Date(2026, 11, 24);
    renderHolidayDecoration(dec24);
    const first = layers()[0];
    expect(first?.innerHTML).toContain('holiday-sleigh');
    const sleigh = first?.querySelector('.holiday-sleigh');
    expect(sleigh).not.toBeNull();
    expect(sleigh?.removed).toBe(false);
    sleigh?.dispatch('animationend');
    expect(sleigh?.removed).toBe(true);

    store.set('glp_holiday_decoration', 'off');
    renderHolidayDecoration(dec24);
    expect(layers()).toHaveLength(0);
    store.set('glp_holiday_decoration', 'on');
    renderHolidayDecoration(dec24);
    const again = layers()[0];
    expect(again?.innerHTML).not.toContain('holiday-sleigh');
    expect(again?.innerHTML).toContain('holiday-figures');
  });

  it('wires without a switch in the page', async () => {
    const { wireHolidayDecoration, HOLIDAY_DECORATION_KEY } = await loadModule();
    expect(HOLIDAY_DECORATION_KEY).toBe('glp_holiday_decoration');
    expect(() => wireHolidayDecoration()).not.toThrow();
    expect(layers()).toHaveLength(1);
  });

  it('blocked storage still shows the decoration', async () => {
    const saved = g.localStorage;
    const throwing = (): never => { throw new DOMException('The operation is insecure.', 'SecurityError'); };
    Object.defineProperty(g, 'localStorage', { get: throwing, configurable: true });
    try {
      const { renderHolidayDecoration } = await loadModule();
      expect(() => renderHolidayDecoration(new Date(2026, 11, 24))).not.toThrow();
      expect(layers()).toHaveLength(1);
    } finally {
      Object.defineProperty(g, 'localStorage', { value: saved, configurable: true, writable: true });
    }
  });
});

describe('holiday decoration styles', () => {
  it('reduced motion hides snow and sleigh but not the figures', () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    const hiddenByReducedMotion = new Set<string>();
    let namesFigures = false;
    root.walkAtRules('media', (atRule) => {
      if (!/prefers-reduced-motion\s*:\s*reduce/.test(atRule.params)) return;
      atRule.walkRules((rule) => {
        if (rule.selector.includes('.holiday-figures')) namesFigures = true;
        const hidesSleighOrSnow = /\.holiday-snow|\.holiday-sleigh/.test(rule.selector);
        if (!hidesSleighOrSnow) return;
        rule.walkDecls('display', (decl) => {
          if (decl.value.trim() === 'none') {
            if (rule.selector.includes('.holiday-snow')) hiddenByReducedMotion.add('.holiday-snow');
            if (rule.selector.includes('.holiday-sleigh')) hiddenByReducedMotion.add('.holiday-sleigh');
          }
        });
      });
    });
    expect(hiddenByReducedMotion.has('.holiday-snow')).toBe(true);
    expect(hiddenByReducedMotion.has('.holiday-sleigh')).toBe(true);
    expect(namesFigures).toBe(false);
  });

  it('reduced motion lets the train stand still', () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    let found = false;
    root.walkAtRules('media', (atRule) => {
      if (!/prefers-reduced-motion\s*:\s*reduce/.test(atRule.params)) return;
      atRule.walkRules((rule) => {
        if (!rule.selectors.some((s) => s.endsWith('.holiday-train'))) return;
        const decls = new Map<string, string>();
        rule.walkDecls((decl) => { decls.set(decl.prop, decl.value.trim()); });
        expect(decls.get('animation')).toBe('none');
        expect(decls.get('transform')).toBeTruthy();
        expect(decls.get('display')).not.toBe('none');
        found = true;
      });
    });
    expect(found).toBe(true);
  });

  it('a running shot hides and pauses snow and sleigh', async () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    let matched = false;
    root.walkRules((rule) => {
      if (!rule.selector.includes('#btnLive.live-brewing')) return;
      const selectors = rule.selectors;
      const coversSnow = selectors.some((s) => s.endsWith('.holiday-snow'));
      const coversSnowFlake = selectors.some((s) => s.endsWith('.holiday-snow i'));
      const coversSleigh = selectors.some((s) => s.endsWith('.holiday-sleigh'));
      if (!coversSnow || !coversSnowFlake || !coversSleigh) return;
      const decls = new Map<string, string>();
      rule.walkDecls((decl) => { decls.set(decl.prop, decl.value.trim()); });
      if (decls.get('visibility') === 'hidden' && decls.get('animation-play-state') === 'paused') matched = true;
    });
    expect(matched).toBe(true);

    const liveBtn = new FakeElement();
    const badge = new FakeElement();
    const text = new FakeElement();
    extras.set('btnLive', liveBtn);
    extras.set('live-status-badge', badge);
    extras.set('live-status-text', text);
    vi.resetModules();
    const { S } = await import('../public-src/state/index.js');
    S.currentLang = 'en';
    const { setLiveBadge } = await import('../public-src/views/live.js');

    setLiveBadge('brewing');
    expect(liveBtn.classList.contains('live-brewing')).toBe(true);
    setLiveBadge('idle');
    expect(liveBtn.classList.contains('live-brewing')).toBe(false);
    setLiveBadge('brewing');
    expect(liveBtn.classList.contains('live-brewing')).toBe(true);
    setLiveBadge('flushing');
    expect(liveBtn.classList.contains('live-brewing')).toBe(false);
  });

  it('a running shot stops the train but keeps it visible', () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    let found = false;
    root.walkRules((rule) => {
      if (!rule.selector.includes('#btnLive.live-brewing')) return;
      if (!rule.selectors.some((s) => s.endsWith('.holiday-train'))) return;
      const decls = new Map<string, string>();
      rule.walkDecls((decl) => { decls.set(decl.prop, decl.value.trim()); });
      expect(decls.get('animation-play-state')).toBe('paused');
      expect(decls.has('visibility')).toBe(false);
      expect(decls.has('display')).toBe(false);
      found = true;
    });
    expect(found).toBe(true);
  });

  it('the layer never takes clicks', () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    let layerRule: Rule | undefined;
    root.walkRules((rule) => {
      if (rule.selector === '.holiday-layer') layerRule = rule;
    });
    expect(layerRule).toBeDefined();
    const decls = new Map<string, string>();
    layerRule?.walkDecls((decl) => { decls.set(decl.prop, decl.value.trim()); });
    expect(decls.get('pointer-events')).toBe('none');
    expect(decls.get('z-index')).toBe('var(--z-holiday)');
  });

  it('the snow only animates transforms', () => {
    const root = postcss.parse(CSS, { from: CSS_PATH });
    const names = ['holiday-sway', 'holiday-fall', 'holiday-fly', 'holiday-train'];
    const found = new Set<string>();
    root.walkAtRules('keyframes', (atRule) => {
      if (!names.includes(atRule.params.trim())) return;
      found.add(atRule.params.trim());
      atRule.walkDecls((decl) => {
        expect(decl.prop, `${atRule.params} ${decl.prop}`).toBe('transform');
      });
    });
    expect([...found].sort()).toEqual([...names].sort());
  });

  it('the snow has its own colour per theme', () => {
    const tokens = postcss.parse(TOKENS, { from: TOKENS_PATH });
    const snowIn = (selector: string): string[] => {
      const values: string[] = [];
      tokens.walkRules((rule) => {
        if (rule.parent?.type !== 'root' || rule.selector.trim() !== selector) return;
        rule.walkDecls('--snow', (decl) => { values.push(decl.value.trim()); });
      });
      return values;
    };
    const dark = snowIn(':root');
    const light = snowIn('[data-theme="light"]');
    expect(dark).toHaveLength(1);
    expect(dark[0]).toBe('color-mix(in srgb, var(--ice) 15%, var(--paper))');
    expect(light).toEqual(['var(--ice)']);

    const root = postcss.parse(CSS, { from: CSS_PATH });
    let gradients = 0;
    root.walkRules(/^\.holiday-snow i:nth-child\(\d+\)$/, (rule) => {
      rule.walkDecls('background-image', (decl) => {
        gradients++;
        expect(decl.value).toContain('var(--snow)');
        expect(decl.value).not.toContain('var(--ice)');
      });
    });
    expect(gradients).toBe(3);
  });
});
