import { describe, it, expect, beforeEach } from 'vitest';

// sidebar.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/sidebar-month-toggle.test.ts). vitest's
// node environment has no browser globals, so the fakes go through a loose
// view of globalThis rather than satisfying the full Storage/Navigator/
// Document shapes (the same bridge test/dev-banner.test.ts uses).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { filterShots, setBeanFilter, clearBeanFilter } = await import('../public-src/components/sidebar.js');

// filterShots() now rebuilds the list from matching shots, so this needs the
// same minimal DOM node factory as test/sidebar-lazy-month-groups.test.ts.
interface FakeNode {
  tagName: string;
  id: string;
  dataset: Record<string, string>;
  style: Record<string, string>;
  children: FakeNode[];
  textContent: string;
  title: string;
  type: string;
  innerHTML: string;
  className: string;
  ariaLabel: string | null;
  _cls: Set<string>;
  nextElementSibling: FakeNode | null;
  classList: {
    add: (...c: string[]) => void;
    remove: (...c: string[]) => void;
    contains: (c: string) => boolean;
    toggle: (c: string) => void;
  };
  appendChild: (c: FakeNode) => FakeNode;
  setAttribute: (name: string, value: string) => void;
}

function makeNode(tag: string): FakeNode {
  let html = '';
  const node: FakeNode = {
    tagName: tag,
    id: '',
    dataset: {},
    style: {},
    children: [],
    textContent: '',
    title: '',
    type: '',
    get innerHTML() { return html; },
    set innerHTML(v: string) { html = String(v); if (v === '') node.children = []; },
    ariaLabel: null,
    _cls: new Set<string>(),
    nextElementSibling: null,
    get className() { return [...this._cls].join(' '); },
    set className(v: string) { this._cls = new Set(String(v).split(/\s+/).filter(Boolean)); },
    classList: {
      add: (...c: string[]) => c.forEach(x => node._cls.add(x)),
      remove: (...c: string[]) => c.forEach(x => node._cls.delete(x)),
      contains: (x: string) => node._cls.has(x),
      toggle: (x: string) => { if (node._cls.has(x)) node._cls.delete(x); else node._cls.add(x); },
    },
    appendChild(c: FakeNode) {
      const prev = this.children[this.children.length - 1];
      if (prev) prev.nextElementSibling = c;
      c.nextElementSibling = null;
      this.children.push(c);
      return c;
    },
    setAttribute: () => {},
  };
  return node;
}

function collect(root: FakeNode, pred: (n: FakeNode) => boolean, acc: FakeNode[] = []): FakeNode[] {
  for (const ch of root.children) {
    if (pred(ch)) acc.push(ch);
    collect(ch, pred, acc);
  }
  return acc;
}

let shotsEl: FakeNode;

function fakeShotsDom(_shotIds: number[]) {
  shotsEl = makeNode('div');
  shotsEl.id = 'shots';
  const indicator = makeNode('div');
  indicator.id = 'beanFilterIndicator';
  g.document = {
    createElement: makeNode,
    getElementById: (id: string) => {
      if (id === 'shots') return shotsEl;
      if (id === 'beanFilterIndicator') return indicator;
      return collect(shotsEl, n => n.id === id)[0] || null;
    },
    querySelectorAll: (sel: string) => {
      if (sel.includes('.shot-wrapper')) return collect(shotsEl, n => n.classList.contains('shot-wrapper'));
      if (sel.includes('.sidebar-month-body')) return collect(shotsEl, n => n.classList.contains('sidebar-month-body'));
      if (sel.includes('.day-sep')) return collect(shotsEl, n => n.classList.contains('day-sep'));
      return [];
    },
    querySelector: () => null,
  };
  return { shotsEl, indicator };
}

const rowIds = (): string[] => collect(shotsEl, n => n.classList.contains('shot-wrapper')).map(n => n.id);

describe('bean filter (shot history, #beanfilter)', () => {
  beforeEach(() => {
    S.beanFilter = null;
    S.currentFilter = '';
    S.machines = [];
    S._expandedMonths = new Set();
    S.currentSort = 'newest';
    S.sortAsc = false;
    S.coffeeLibrary = { beans: [{ id: 1, name: 'Ethiopia Yirgacheffe' }, { id: 2, name: 'Brazil Santos' }], grinders: [] };
  });

  it('shows only shots resolving to the filtered bean by beanId', () => {
    S.shots = [
      { id: 100, timestamp: 0, annotation: { beanId: 1, coffee: 'Ethiopia Yirgacheffe' } },
      { id: 101, timestamp: 0, annotation: { beanId: 2, coffee: 'Brazil Santos' } },
    ];
    fakeShotsDom([]);
    setBeanFilter(1, 'Ethiopia Yirgacheffe');
    expect(rowIds()).toEqual(['wrapper-100']);
  });

  it('falls back to raw name matching when the filtered bean no longer resolves in the library (deleted since the filter was set)', () => {
    S.shots = [
      { id: 200, timestamp: 0, annotation: { coffee: 'Discontinued Bean' } }, // no beanId, and no current library bean by this name
      { id: 201, timestamp: 0, annotation: { coffee: 'Brazil Santos' } },
    ];
    fakeShotsDom([]);
    setBeanFilter(99, 'Discontinued Bean');
    expect(rowIds()).toEqual(['wrapper-200']);
  });

  it('ANDs with the free-text search instead of replacing it', () => {
    S.shots = [
      { id: 300, timestamp: 0, profile: { name: 'V60 Filter' }, annotation: { beanId: 1, coffee: 'Ethiopia Yirgacheffe' } },
      { id: 301, timestamp: 0, profile: { name: 'Espresso Ristretto' }, annotation: { beanId: 1, coffee: 'Ethiopia Yirgacheffe' } },
    ];
    fakeShotsDom([]);
    setBeanFilter(1, 'Ethiopia Yirgacheffe');
    filterShots('ristretto');
    expect(rowIds()).toEqual(['wrapper-301']);
  });

  it('clearBeanFilter() restores every shot (subject only to any active text search)', () => {
    const now = Math.floor(Date.now() / 1000);
    S.shots = [
      { id: 400, timestamp: now, annotation: { beanId: 1, coffee: 'Ethiopia Yirgacheffe' } },
      { id: 401, timestamp: now, annotation: { beanId: 2, coffee: 'Brazil Santos' } },
    ];
    const { indicator } = fakeShotsDom([]);
    setBeanFilter(1, 'Ethiopia Yirgacheffe');
    expect(rowIds()).toEqual(['wrapper-400']);

    clearBeanFilter();
    expect(rowIds()).toEqual(expect.arrayContaining(['wrapper-400', 'wrapper-401']));
    expect(indicator.style.display).toBe('none');
  });

  it('shows the active-filter indicator with the bean name while set', () => {
    S.shots = [];
    const { indicator } = fakeShotsDom([]);
    setBeanFilter(2, 'Brazil Santos');
    expect(indicator.style.display).toBe('');
    expect(indicator.innerHTML).toContain('Brazil Santos');
  });
});
