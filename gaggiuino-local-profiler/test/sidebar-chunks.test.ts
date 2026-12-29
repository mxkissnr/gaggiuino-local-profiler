import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

interface FakeNode {
  tagName: string;
  id: string;
  dataset: Record<string, string>;
  style: Record<string, string>;
  children: FakeNode[];
  textContent: string;
  title: string;
  type: string;
  className: string;
  innerHTML: string;
  ariaLabel: string | null;
  _attrs: Record<string, string>;
  nextElementSibling: FakeNode | null;
  _parent: FakeNode | null;
  classList: {
    add: (...c: string[]) => void;
    remove: (...c: string[]) => void;
    contains: (c: string) => boolean;
    toggle: (c: string) => void;
  };
  appendChild: (c: FakeNode) => FakeNode;
  setAttribute: (name: string, value: string) => void;
  remove: () => void;
  scrollIntoView: () => void;
}

function makeNode(tag: string): FakeNode {
  const classes = new Set<string>();
  let html = '';
  const node: FakeNode = {
    tagName: tag,
    id: '',
    dataset: {},
    style: {},
    children: [],
    textContent: '',
    title: '', type: '',
    ariaLabel: null,
    _attrs: {},
    nextElementSibling: null,
    _parent: null,
    get className() { return [...classes].join(' '); },
    set className(v: string) { classes.clear(); String(v).split(/\s+/).filter(Boolean).forEach(c => classes.add(c)); },
    get innerHTML() { return html; },
    set innerHTML(v: string) { html = String(v); if (v === '') node.children = []; },
    classList: {
      add: (...c: string[]) => c.forEach(x => classes.add(x)),
      remove: (...c: string[]) => c.forEach(x => classes.delete(x)),
      contains: (x: string) => classes.has(x),
      toggle: (x: string) => { if (classes.has(x)) classes.delete(x); else classes.add(x); },
    },
    appendChild(c: FakeNode) {
      const prev = node.children[node.children.length - 1];
      if (prev) prev.nextElementSibling = c;
      c.nextElementSibling = null;
      c._parent = node;
      node.children.push(c);
      return c;
    },
    setAttribute(name: string, value: string) { node._attrs[name] = value; },
    remove() {
      if (!node._parent) return;
      const idx = node._parent.children.indexOf(node);
      if (idx >= 0) node._parent.children.splice(idx, 1);
      node._parent = null;
    },
    scrollIntoView: () => {},
  };
  return node;
}

interface FakeObserver {
  callback: (entries: { isIntersecting: boolean }[]) => void;
  observed: FakeNode | null;
  disconnected: boolean;
  trigger: () => void;
}

const observers: FakeObserver[] = [];

class FakeIntersectionObserver implements FakeObserver {
  callback: (entries: { isIntersecting: boolean }[]) => void;
  observed: FakeNode | null = null;
  disconnected = false;
  constructor(cb: (entries: { isIntersecting: boolean }[]) => void) {
    this.callback = cb;
    observers.push(this);
  }
  observe(el: FakeNode) { this.observed = el; }
  unobserve() { this.observed = null; }
  disconnect() { this.disconnected = true; }
  trigger() { this.callback([{ isIntersecting: true }]); }
}

function collect(root: FakeNode, pred: (n: FakeNode) => boolean, acc: FakeNode[] = []): FakeNode[] {
  for (const ch of root.children) {
    if (pred(ch)) acc.push(ch);
    collect(ch, pred, acc);
  }
  return acc;
}

let shotsEl: FakeNode;

function installDocument(): void {
  shotsEl = makeNode('div');
  shotsEl.id = 'shots';
  const indicator = makeNode('div');
  indicator.id = 'beanFilterIndicator';
  g.document = {
    createElement: makeNode,
    getElementById: (id: string) =>
      id === 'shots' ? shotsEl
        : id === 'beanFilterIndicator' ? indicator
        : collect(shotsEl, n => n.id === id)[0] || null,
    querySelectorAll: (sel: string) => {
      if (sel.includes('.shot-wrapper')) return collect(shotsEl, n => n.classList.contains('shot-wrapper'));
      if (sel.includes('.shot-compare')) return collect(shotsEl, n => n.classList.contains('shot-compare'));
      if (sel.includes('.sidebar-month-body')) return collect(shotsEl, n => n.classList.contains('sidebar-month-body'));
      if (sel.includes('.day-sep')) return collect(shotsEl, n => n.classList.contains('day-sep'));
      return [];
    },
    querySelector: (sel: string) => {
      const m = sel.match(/data-id="([^"]+)"/);
      if (!m) return null;
      return collect(shotsEl, n => n.dataset.action === 'toggle-month-group' && n.dataset.id === m[1])[0] || null;
    },
  };
}

const DAY = 86400000;
const NOW = new Date('2026-09-15T12:00:00Z').getTime();
const mkShot = (id: number, daysAgo = 0) => ({
  id,
  timestamp: Math.floor((NOW - daysAgo * DAY) / 1000),
  profile: { name: `Profile ${id}` },
  annotation: {},
});

const S = (await import('../public-src/state/index.js')).S;
const { renderSidebar, filterShots, setSortMode, buildShotRow } =
  await import('../public-src/components/sidebar.js');

const wrappers = () => collect(shotsEl, n => n.classList.contains('shot-wrapper'));
const wrapperIds = () => wrappers().map(n => n.id.replace('wrapper-', ''));

describe('shot list chunked rendering (#2656)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: NOW });
    observers.length = 0;
    (g as { IntersectionObserver?: unknown }).IntersectionObserver = FakeIntersectionObserver;
    installDocument();
    S._expandedMonths = new Set();
    S.currentFilter = '';
    S.beanFilter = null;
    S.machines = [];
    S.currentSort = 'newest';
    S.sortAsc = false;
    S.primaryShotId = null;
    S.compareShotId = null;
    S.shots = Array.from({ length: 350 }, (_, i) => mkShot(i + 1));
  });

  afterEach(() => {
    vi.useRealTimers();
    delete (g as { IntersectionObserver?: unknown }).IntersectionObserver;
  });

  it('score sort builds 100 rows, then 100 more each time the end is visible', () => {
    setSortMode('score');
    renderSidebar();
    expect(wrappers()).toHaveLength(100);
    expect(observers.length).toBeGreaterThan(0);

    const current = () => observers[observers.length - 1]!;
    const expectedIds = Array.from({ length: 350 }, (_, i) => String(i + 1));
    expect(wrapperIds()).toEqual(expectedIds.slice(0, 100));
    current().trigger();
    expect(wrappers()).toHaveLength(200);
    expect(wrapperIds()).toEqual(expectedIds.slice(0, 200));
    current().trigger();
    expect(wrappers()).toHaveLength(300);
    expect(wrapperIds()).toEqual(expectedIds.slice(0, 300));
    current().trigger();
    expect(wrappers()).toHaveLength(350);
    const ids = wrapperIds();
    expect(ids).toEqual(expectedIds);
    expect(new Set(ids).size).toBe(350);
  });

  it('a search builds rows only for matches across collapsed months', () => {
    S.shots = [
      { ...mkShot(1, 60), profile: { name: 'Old Match' } },
      { ...mkShot(2, 60), profile: { name: 'Other' } },
      mkShot(3, 0),
      { ...mkShot(4, 0), profile: { name: 'Match Me' } },
      { ...mkShot(5, 0), profile: { name: 'Match Also' } },
    ];
    renderSidebar();
    expect(wrapperIds().sort()).toEqual(['3', '4', '5']);
    const expandedBefore = new Set(S._expandedMonths);

    filterShots('match');
    expect(wrapperIds().sort()).toEqual(['1', '4', '5']);
    expect(S._expandedMonths).toEqual(expandedBefore);

    const oldMonth = collect(shotsEl, n => n.classList.contains('sidebar-month-header'))[0];
    expect(oldMonth?.textContent).toMatch(/^▾ /);
    const oldBody = collect(shotsEl, n => n.id?.startsWith('monthGroup-'))[0];
    expect(oldBody?.style.display).toBe('');
    expect(collect(oldBody!, n => n.id === 'wrapper-1')).toHaveLength(1);

    const seps = collect(shotsEl, n => n.classList.contains('day-sep'));
    expect(seps).toHaveLength(1);
    expect(seps[0]?.children[0]?.textContent).toBe('2');
  });

  it('clearing the search restores the month state', () => {
    const d = new Date(NOW - 60 * DAY);
    const oldKey = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
    S._expandedMonths = new Set([oldKey]);
    S.shots = [mkShot(1, 60), mkShot(2, 0)];
    renderSidebar();
    expect(wrapperIds().sort()).toEqual(['1', '2']);

    filterShots('profile 2');
    expect(wrapperIds()).toEqual(['2']);

    filterShots('');
    expect(wrapperIds().sort()).toEqual(['1', '2']);
    const body = collect(shotsEl, n => n.id === `monthGroup-${oldKey}`)[0];
    expect(body?.style.display).toBe('');
    expect(body?.children).toHaveLength(1);
  });

  it('a repeated render keeps the number of built rows and a new sort starts at 100', () => {
    setSortMode('score');
    renderSidebar();
    observers[observers.length - 1]!.trigger();
    expect(wrappers()).toHaveLength(200);

    renderSidebar();
    expect(wrappers()).toHaveLength(200);

    setSortMode('rating');
    renderSidebar();
    expect(wrappers()).toHaveLength(100);
  });

  it('a row built later is marked as open and as compared', () => {
    S.primaryShotId = 150;
    S.compareShotId = 151;
    setSortMode('score');
    renderSidebar();
    observers[observers.length - 1]!.trigger();
    const active = collect(shotsEl, n => n.id === 'wrapper-150')[0];
    const cmp = collect(shotsEl, n => n.id === 'wrapper-151')[0];
    expect(active?.classList.contains('active')).toBe(true);
    expect(cmp?.classList.contains('compare-active')).toBe(true);
    const cmpBtn = collect(cmp!, n => n.classList.contains('shot-compare'))[0];
    expect(cmpBtn?._attrs['aria-pressed']).toBe('true');
  });

  it('buildShotRow builds up to a shot further down, and ignores other ids', () => {
    setSortMode('score');
    renderSidebar();
    expect(wrappers()).toHaveLength(100);
    buildShotRow(250);
    expect(wrappers().length).toBeGreaterThanOrEqual(250);
    const before = wrappers().length;
    buildShotRow(999999);
    expect(wrappers()).toHaveLength(before);
  });

  it('buildShotRow does nothing for a shot the search leaves out or one in a collapsed month', () => {
    S._expandedMonths = new Set();
    S.shots = [mkShot(1, 60), { ...mkShot(2, 0), profile: { name: 'Only This' } }];
    renderSidebar();
    expect(wrapperIds()).toEqual(['2']);
    buildShotRow(1);
    expect(wrapperIds()).toEqual(['2']);

    filterShots('only this');
    expect(wrapperIds()).toEqual(['2']);
    buildShotRow(1);
    expect(wrapperIds()).toEqual(['2']);
  });

  it('without IntersectionObserver every row is built', () => {
    delete (g as { IntersectionObserver?: unknown }).IntersectionObserver;
    setSortMode('score');
    renderSidebar();
    expect(wrappers()).toHaveLength(350);
  });
});
