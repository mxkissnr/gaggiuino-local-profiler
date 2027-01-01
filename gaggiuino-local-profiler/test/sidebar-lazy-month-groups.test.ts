import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

// Pin "now" so the OLD_A/OLD_B/OLD_C day offsets below always land three
// full calendar months back with every shot in the same month. Without this
// the test rotted whenever the real date made a 3-day offset window straddle
// a month boundary (it did on 2026-09-10).
const FIXED_NOW = new Date('2026-09-15T12:00:00Z');

// sidebar.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/sidebar-month-toggle.test.ts).
// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge test/machine-accent-theme.test.ts uses)
// so the minimal fakes below need not satisfy the full Storage/Navigator/
// Window shapes.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };
g.window       ??= {};

const { S } = await import('../public-src/state/index.js');
const { renderSidebar, toggleMonthGroup, revealShotMonth, filterShots, clearShotFilter } =
  await import('../public-src/components/sidebar.js');

// #969: renderSidebar()/_buildShotWrapper() build real DOM nodes, so this
// needs a fuller fake document than the other sidebar tests — a node factory
// with classList/style/dataset/children plus sibling links (filterShots()
// walks nextElementSibling), still no jsdom/happy-dom dependency. Only the
// handful of selectors sidebar.ts actually queries are implemented.
let shotsEl: FakeNode;

// The slice of HTMLElement the factory below builds: sidebar.ts reads
// classList/style/dataset/children plus the sibling links filterShots() walks.
interface FakeNode {
  tagName: string;
  dataset: Record<string, string>;
  style: Record<string, string>;
  children: FakeNode[];
  _cls: Set<string>;
  _html: string;
  textContent: string;
  id: string;
  title: string;
  type: string;
  onclick: (() => void) | null;
  nextElementSibling: FakeNode | null;
  className: string;
  innerHTML: string;
  classList: {
    add: (...c: string[]) => void;
    remove: (...c: string[]) => void;
    contains: (c: string) => boolean;
  };
  appendChild: (c: FakeNode) => FakeNode;
  ariaLabel: string | null;
  setAttribute: (name: string, value: string) => void;
  _attrs: Record<string, string>;
}

function makeNode(tag: string): FakeNode {
  const node: FakeNode = {
    tagName: tag,
    dataset: {},
    style: {},
    children: [],
    _cls: new Set<string>(),
    _html: '',
    textContent: '',
    id: '', title: '', type: '', onclick: null,
    nextElementSibling: null,
    get className() { return [...this._cls].join(' '); },
    set className(v: string) { this._cls = new Set(String(v).split(/\s+/).filter(Boolean)); },
    get innerHTML() { return this._html; },
    set innerHTML(v: string) { this._html = String(v); if (v === '') this.children = []; },
    classList: {
      add: (...c: string[]) => c.forEach(x => node._cls.add(x)),
      remove: (...c: string[]) => c.forEach(x => node._cls.delete(x)),
      contains: (x: string) => node._cls.has(x),
    },
    appendChild(c: FakeNode) {
      const prev = this.children[this.children.length - 1];
      if (prev) prev.nextElementSibling = c;
      c.nextElementSibling = null;
      this.children.push(c);
      return c;
    },
    ariaLabel: null,
    _attrs: {},
    setAttribute(name: string, value: string) { node._attrs[name] = value; },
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

function installDocument(): void {
  shotsEl = makeNode('div');
  shotsEl.id = 'shots';
  g.document = {
    createElement: makeNode,
    getElementById: (id: string) =>
      (id === 'shots' ? shotsEl : collect(shotsEl, n => n.id === id)[0] || null),
    querySelectorAll: (sel: string) => {
      if (sel.includes('.shot-wrapper')) return collect(shotsEl, n => n.classList.contains('shot-wrapper'));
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
// Relative to FIXED_NOW, not the real clock — the month keys are derived the
// same way the shots are seeded, so they can't drift apart as real time moves.
const monthKeyOf = (daysAgo: number): string => {
  const d = new Date(FIXED_NOW.getTime() - daysAgo * DAY);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
};
const mkShot = (id: number, daysAgo: number) => ({
  id,
  timestamp: Math.floor((Date.now() - daysAgo * DAY) / 1000),
  profile: { name: `Profile ${id}` },
  annotation: {},
});

const countWrappers = () => collect(shotsEl, n => n.classList.contains('shot-wrapper')).length;
const monthBody = (key: string): FakeNode => {
  const body = collect(shotsEl, n => n.id === `monthGroup-${key}`)[0];
  if (body === undefined) throw new Error(`missing month group ${key}`);
  return body;
};

// Three fully-distinct older calendar months (well past the 14-day recent
// window) plus three shots in the last few days. Offsets chosen so that,
// relative to FIXED_NOW, each 3-day window sits mid-month.
const OLD_A = 153, OLD_B = 92, OLD_C = 31;
const KEY_A = monthKeyOf(OLD_A), KEY_B = monthKeyOf(OLD_B), KEY_C = monthKeyOf(OLD_C);

function seedShots() {
  S.shots = [
    mkShot(1, OLD_A + 2), mkShot(2, OLD_A + 1), mkShot(3, OLD_A),
    mkShot(4, OLD_B + 2), mkShot(5, OLD_B + 1), mkShot(6, OLD_B),
    mkShot(7, OLD_C + 2), mkShot(8, OLD_C + 1), mkShot(9, OLD_C),
    mkShot(10, 2), mkShot(11, 1), mkShot(12, 0),
  ];
}

describe('aborted shot mark (#2272)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: FIXED_NOW });
    installDocument();
    S._expandedMonths = new Set();
    S.currentFilter = '';
    S.beanFilter = null;
    S.machines = [];
    S.currentSort = 'newest';
    S.sortAsc = false;
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const rowHtml = (id: number): string => {
    const wrapper = collect(shotsEl, n => n.id === `wrapper-${id}`)[0];
    if (wrapper === undefined) throw new Error(`missing wrapper ${id}`);
    return collect(wrapper, n => n.classList.contains('shot'))[0]?.innerHTML ?? '';
  };

  it('marks a row the server flags as aborted instead of showing a score', () => {
    S.shots = [{ ...mkShot(2, 0), aborted: true }, mkShot(1, 0)];
    renderSidebar();
    expect(rowHtml(2)).toContain('<span class="badge">Aborted</span>');
    expect(rowHtml(1)).not.toContain('Aborted');
  });

  it('names each compare button after its shot (#2420)', () => {
    S.shots = [{ ...mkShot(10000331, 0), nativeId: 331 }, mkShot(12, 0)];
    renderSidebar();
    const labels = collect(shotsEl, n => n.classList.contains('shot-compare')).map(n => n.ariaLabel);
    expect(labels).toHaveLength(2);
    expect(labels).toEqual(expect.arrayContaining(['Compare with shot 331', 'Compare with shot 12']));
  });
});

describe('sidebar lazy month groups (#969)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: FIXED_NOW });
    installDocument();
    S._expandedMonths = new Set();
    S.currentFilter = '';
    S.beanFilter = null;
    S.machines = [];
    S.currentSort = 'newest';
    S.sortAsc = false;
    seedShots();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('opens only the month of the open shot (#2621)', () => {
    seedShots();
    renderSidebar();
    revealShotMonth(5);
    expect(collect(shotsEl, n => n.id === 'wrapper-5')).toHaveLength(1);
    expect([...S._expandedMonths]).toEqual([KEY_B]);
    revealShotMonth(5);
    revealShotMonth(12);
    revealShotMonth(null);
    expect([...S._expandedMonths]).toEqual([KEY_B]);
  });

  it('builds wrappers only for recent day-groups, not for collapsed months', () => {
    renderSidebar();
    // 3 recent shots rendered; the 9 shots across 3 collapsed months are not.
    expect(countWrappers()).toBe(3);
    // The month bodies still exist (so the accordion headers have a target)
    // but are empty and hidden.
    for (const key of [KEY_A, KEY_B, KEY_C]) {
      const body = monthBody(key);
      expect(body).toBeTruthy();
      expect(body.children.length).toBe(0);
      expect(body.style.display).toBe('none');
    }
  });

  it('a bean filter builds rows only for the months with matches', () => {
    for (const s of S.shots) s.annotation = { coffee: s.id === 5 ? 'Guji' : 'Santos' };
    S.beanFilter = { id: 99, name: 'Guji' };
    renderSidebar();
    const shown = collect(shotsEl, n => n.classList.contains('shot-wrapper')).map(n => n.id);
    expect(shown).toEqual(['wrapper-5']);
    expect(monthBody(KEY_B).style.display).toBe('');
    expect(collect(shotsEl, n => n.id === `monthGroup-${KEY_A}`)).toHaveLength(0);
    expect(collect(shotsEl, n => n.id === `monthGroup-${KEY_C}`)).toHaveLength(0);
  });

  it('toggleMonthGroup builds a collapsed month on first expand, and does not rebuild on later toggles', () => {
    renderSidebar();
    expect(countWrappers()).toBe(3);

    toggleMonthGroup(KEY_C);
    expect(monthBody(KEY_C).children.length).toBe(3);
    expect(monthBody(KEY_C).style.display).toBe('');
    expect(countWrappers()).toBe(6);
    expect(S._expandedMonths.has(KEY_C)).toBe(true);

    toggleMonthGroup(KEY_C); // collapse
    expect(monthBody(KEY_C).style.display).toBe('none');
    expect(countWrappers()).toBe(6); // wrappers kept, just hidden

    toggleMonthGroup(KEY_C); // expand again — already built, no duplicates
    expect(monthBody(KEY_C).children.length).toBe(3);
    expect(countWrappers()).toBe(6);
  });

  it('a month already in S._expandedMonths renders built and visible', () => {
    S._expandedMonths.add(KEY_B);
    renderSidebar();
    expect(monthBody(KEY_B).children.length).toBe(3);
    expect(monthBody(KEY_B).style.display).toBe('');
    // recent (3) + the pre-expanded month (3); the other two months stay lazy.
    expect(countWrappers()).toBe(6);
    expect(monthBody(KEY_A).children.length).toBe(0);
    expect(monthBody(KEY_C).children.length).toBe(0);
  });

  it('filterShots with a query materialises every not-yet-built month body before filtering', () => {
    renderSidebar();
    expect(countWrappers()).toBe(3);

    filterShots('profile'); // matches every shot's profile name

    expect(countWrappers()).toBe(12);
    for (const key of [KEY_A, KEY_B, KEY_C]) {
      expect(monthBody(key).children.length).toBe(3);
    }
    // every wrapper matches the query, so none is hidden
    const hidden = collect(shotsEl, n => n.classList.contains('shot-wrapper'))
      .filter(w => w.style.display === 'none');
    expect(hidden.length).toBe(0);
  });

  it('clearing the query restores the session collapse state (built rows stay, just hidden)', () => {
    renderSidebar();
    filterShots('profile'); // builds all month bodies
    filterShots('');        // query cleared

    // KEY_A was never in S._expandedMonths, so it collapses again with an
    // empty body (its rows were not built).
    expect(monthBody(KEY_A).children.length).toBe(0);
    expect(monthBody(KEY_A).style.display).toBe('none');
  });

  it('an active text search does not linearly re-scan S.shots per wrapper', () => {
    renderSidebar();
    filterShots('profile');
    // S.shots.find is gone from the per-wrapper loop; a Getter trap on the
    // array proves .find is not called during filtering.
    const orig = S.shots;
    let findCalls = 0;
    S.shots = new Proxy(orig, {
      get(target, prop, recv) {
        if (prop === 'find') { findCalls++; return target.find.bind(target); }
        return Reflect.get(target, prop, recv) as unknown;
      },
    });
    filterShots('pro');
    S.shots = orig;
    expect(findCalls).toBe(0);
  });

  it('heads each recent day with the shared section title and counts its visible shots (#2152)', () => {
    renderSidebar();
    const seps = collect(shotsEl, n => n.classList.contains('day-sep'));
    expect(seps.length).toBe(3);
    for (const sep of seps) {
      expect(sep.classList.contains('section-title')).toBe(true);
      expect(sep.children[0]?.className).toBe('section-title__count');
      expect(sep.children[0]?.textContent).toBe('1');
    }
    filterShots('Profile 12');
    const filteredSeps = collect(shotsEl, n => n.classList.contains('day-sep'));
    expect(filteredSeps).toHaveLength(1);
    expect(filteredSeps[0]?.children[0]?.textContent).toBe('1');
  });
});

describe('quick rating strip on the newest unrated shot (#2226)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: FIXED_NOW });
    installDocument();
    S._expandedMonths = new Set();
    S.currentFilter = '';
    S.beanFilter = null;
    S.machines = [];
    S.currentSort = 'newest';
    S.sortAsc = false;
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const only = (nodes: FakeNode[], what: string): FakeNode => {
    expect(nodes.length).toBe(1);
    const node = nodes[0];
    if (node === undefined) throw new Error(`missing ${what}`);
    return node;
  };

  it('shows the strip on the newest unrated shot only', () => {
    S.shots = [mkShot(2, 0), mkShot(1, 1)];
    renderSidebar();

    // Exactly one strip, and it belongs to the newest shot's wrapper.
    expect(collect(shotsEl, n => n.classList.contains('shot-quick-rating')).length).toBe(1);
    const strip = only(collect(shotsEl, n => n.classList.contains('shot-quick-rating')), 'strip');
    const wrapper = only(collect(shotsEl, n => n.id === 'wrapper-2'), 'wrapper 2');
    expect(wrapper.classList.contains('shot-wrapper--rate')).toBe(true);
    expect(wrapper.children.includes(strip)).toBe(true);
    expect(strip.innerHTML).toContain('data-shot-id="2"');
    expect(strip.innerHTML).not.toContain('quick-rate-dismiss');

    // A sibling of .shot, never inside it, so a strip tap cannot open the shot.
    const shot = only(collect(wrapper, n => n.classList.contains('shot')), 'newest .shot');
    expect(wrapper.children.indexOf(strip)).toBeGreaterThan(wrapper.children.indexOf(shot));

    // The older unrated shot gets no strip and no wrap class.
    const older = only(collect(shotsEl, n => n.id === 'wrapper-1'), 'wrapper 1');
    expect(older.classList.contains('shot-wrapper--rate')).toBe(false);
    expect(collect(older, n => n.classList.contains('shot-quick-rating')).length).toBe(0);
  });

  it('shows no strip once the newest shot is rated', () => {
    S.shots = [{ ...mkShot(2, 0), annotation: { rating: 4 } }, mkShot(1, 1)];
    renderSidebar();

    expect(collect(shotsEl, n => n.classList.contains('shot-quick-rating')).length).toBe(0);
    // Shot 1 is still unrated but older, so it must not inherit the strip.
    const newer = only(collect(shotsEl, n => n.id === 'wrapper-2'), 'wrapper 2');
    const older = only(collect(shotsEl, n => n.id === 'wrapper-1'), 'wrapper 1');
    expect(newer.classList.contains('shot-wrapper--rate')).toBe(false);
    expect(older.classList.contains('shot-wrapper--rate')).toBe(false);
  });
});

describe('date-unknown shots (#2278)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: FIXED_NOW });
    installDocument();
    S._expandedMonths = new Set();
    S.currentFilter = '';
    S.beanFilter = null;
    S.machines = [];
    S.currentSort = 'newest';
    S.sortAsc = false;
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const rowOf = (id: number): string => {
    const wrapper = collect(shotsEl, n => n.id === `wrapper-${id}`)[0];
    if (wrapper === undefined) throw new Error(`missing wrapper ${id}`);
    return collect(wrapper, n => n.classList.contains('shot'))[0]?.innerHTML ?? '';
  };

  it('lists date-unknown shots under their own header with a badge instead of a time', () => {
    S.shots = [mkShot(1, 0), { ...mkShot(2, 0), timestamp: 16, dateUnknown: true }];
    renderSidebar();
    const seps = collect(shotsEl, n => n.classList.contains('day-sep'));
    const undatedSep = seps.find(n => n.dataset.dayKey === 'unknown');
    if (undatedSep === undefined) throw new Error('missing date-unknown header');
    expect(undatedSep.textContent).toContain('Date unknown');
    // Headed like a day group: the shared section title with a counter.
    expect(undatedSep.children[0]?.className).toBe('section-title__count');
    expect(undatedSep.children[0]?.textContent).toBe('1');
    // Last of the headers, i.e. after every dated group.
    expect(seps.indexOf(undatedSep)).toBe(seps.length - 1);
    const monthHeaders = collect(shotsEl, n => n.classList.contains('sidebar-month-header'));
    expect(monthHeaders.map(n => n.textContent ?? '').join(' ')).not.toContain('1970');
    const row = rowOf(2);
    expect(row).toContain('<span class="badge">Date unknown</span>');
    expect(row).not.toContain('shot-time');
  });

  it('marks the row in the score sort, where there are no group headers', () => {
    S.currentSort = 'score';
    S.shots = [mkShot(1, 0), { ...mkShot(2, 0), timestamp: 16, dateUnknown: true }];
    renderSidebar();
    expect(collect(shotsEl, n => n.classList.contains('day-sep')).length).toBe(0);
    expect(rowOf(2)).toContain('<span class="badge">Date unknown</span>');
    expect(rowOf(2)).not.toContain('shot-time');
    expect(rowOf(1)).not.toContain('Date unknown');
  });
});

describe('search without a match (#2675)', () => {
  it('says so, and its button brings the list back', () => {
    vi.useFakeTimers({ now: FIXED_NOW });
    installDocument();
    S.beanFilter = null;
    S.currentSort = 'newest';
    seedShots();

    filterShots('no such shot');
    expect(countWrappers()).toBe(0);
    expect(shotsEl.innerHTML).toContain('data-action="clear-shot-filter"');

    clearShotFilter();
    expect(S.currentFilter).toBe('');
    expect(countWrappers()).toBeGreaterThan(0);
    vi.useRealTimers();
  });
});
