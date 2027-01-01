import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import postcss from 'postcss';

// library.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as the other library tests).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };

// saveBeanAddBag() drives saveBeanInternal, which calls into the library API;
// mocking it keeps the test off the network and lets it return a canned bean.
// getFreshness stands in for GET /api/library/freshness (#2388): it answers a
// level's built-in peak window, light 21–45 and dark 8–18.
const mocks = vi.hoisted(() => ({
  saveBean: vi.fn(), updateBeanBag: vi.fn(), toast: vi.fn(),
  getFreshness: vi.fn((q: { level?: string | null }) => {
    const peak = q.level === 'light' ? { peakFrom: 21, peakUntil: 45 } : { peakFrom: 8, peakUntil: 18 };
    const windows = { degasUntil: 5, ...peak, fadingUntil: 70 };
    return Promise.resolve({ state: null, windows, defaults: windows, source: 'level', level: q.level ?? null });
  }),
}));
vi.mock('../public-src/api/library.js', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../public-src/api/library.js')>();
  return { ...actual, saveBean: mocks.saveBean, updateBeanBag: mocks.updateBeanBag, getFreshness: mocks.getFreshness };
});
vi.mock('../public-src/components/toast.js', () => ({ showToast: mocks.toast }));

type Listener = (event: FakeEvent) => void;
interface FakeEvent { target?: unknown; key?: string; preventDefault?: () => void }

class FakeClassList {
  private readonly host: FakeElement;

  constructor(host: FakeElement) {
    this.host = host;
  }

  private names(): Set<string> {
    return new Set(this.host.className.split(' ').filter(Boolean));
  }

  add(...names: string[]): void {
    const set = this.names();
    names.forEach(n => set.add(n));
    this.host.className = [...set].join(' ');
  }

  remove(...names: string[]): void {
    const set = this.names();
    names.forEach(n => set.delete(n));
    this.host.className = [...set].join(' ');
  }

  contains(name: string): boolean {
    return this.names().has(name);
  }

  toggle(name: string, force?: boolean): boolean {
    const on = force ?? !this.contains(name);
    if (on) this.add(name); else this.remove(name);
    return on;
  }
}

// A small but tree-aware fake DOM: the form sheet moves #beanAddForm between
// parents, so appendChild/insertBefore/parentNode/nextSibling are real here.
class FakeElement {
  id = '';
  className = '';
  style: Record<string, string> = {};
  dataset: Record<string, string> = {};
  innerHTML = '';
  textContent = '';
  hidden = false;
  value = '';
  checked = false;
  disabled = false;
  type = '';
  parentNode: FakeElement | null = null;
  readonly children: FakeElement[] = [];
  readonly attributes = new Map<string, string>();
  readonly listeners = new Map<string, Listener[]>();
  readonly classList: FakeClassList;
  private readonly docRef: FakeDocument;

  constructor(docRef: FakeDocument) {
    this.docRef = docRef;
    this.classList = new FakeClassList(this);
  }

  get firstChild(): FakeElement | null {
    return this.children[0] ?? null;
  }

  get nextSibling(): FakeElement | null {
    const parent = this.parentNode;
    if (!parent) return null;
    const index = parent.children.indexOf(this);
    return index >= 0 ? (parent.children[index + 1] ?? null) : null;
  }

  appendChild(child: FakeElement): FakeElement {
    child.detach();
    child.parentNode = this;
    this.children.push(child);
    this.docRef.register(child);
    return child;
  }

  prepend(node: FakeElement): void {
    this.insertBefore(node, this.firstChild);
  }

  insertBefore(node: FakeElement, ref: FakeElement | null): FakeElement {
    node.detach();
    node.parentNode = this;
    if (ref) {
      const index = this.children.indexOf(ref);
      if (index >= 0) { this.children.splice(index, 0, node); return node; }
    }
    this.children.push(node);
    return node;
  }

  removeChild(child: FakeElement): void {
    const index = this.children.indexOf(child);
    if (index >= 0) { this.children.splice(index, 1); child.parentNode = null; }
  }

  remove(): void {
    this.detach();
  }

  detach(): void {
    this.parentNode?.removeChild(this);
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
    if (name === 'hidden') this.hidden = true;
  }

  removeAttribute(name: string): void {
    this.attributes.delete(name);
    if (name === 'hidden') this.hidden = false;
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  addEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  removeEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type);
    if (list) this.listeners.set(type, list.filter(entry => entry !== listener));
  }

  dispatch(type: string, event: FakeEvent = {}): void {
    for (const listener of this.listeners.get(type) ?? []) {
      listener({ target: this, preventDefault: () => {}, ...event });
    }
  }

  focus(): void {
    this.docRef.activeElement = this;
  }

  querySelector(selector: string): FakeElement | null {
    for (const child of this.children) {
      if (this.matches(child, selector)) return child;
      const nested = child.querySelector(selector);
      if (nested) return nested;
    }
    return null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    const found: FakeElement[] = [];
    const walk = (el: FakeElement): void => {
      for (const child of el.children) {
        if (this.matches(child, selector)) found.push(child);
        walk(child);
      }
    };
    walk(this);
    return found;
  }

  private matches(el: FakeElement, selector: string): boolean {
    if (selector.startsWith('.')) return el.classList.contains(selector.slice(1));
    if (selector.startsWith('#')) return el.id === selector.slice(1);
    return false;
  }
}

class FakeDocument {
  readonly body = new FakeElement(this);
  readonly documentElement = new FakeElement(this);
  activeElement: FakeElement | null = null;
  private readonly nodes = new Map<string, FakeElement>();
  private readonly listeners = new Map<string, Listener[]>();

  constructor() {
    this.documentElement.id = 'html';
  }

  createElement(): FakeElement {
    return new FakeElement(this);
  }

  register(el: FakeElement): void {
    if (el.id) this.nodes.set(el.id, el);
  }

  getElementById(id: string): FakeElement | null {
    const known = this.nodes.get(id);
    if (known) return known;
    const found = this.body.querySelector(`#${id}`);
    if (found) { this.nodes.set(id, found); return found; }
    // The sheet hosts must genuinely be created, never auto-vivified, so a
    // missing host stays observable. Everything else (the ~25 form fields)
    // is a permissive stub, like the other library tests.
    if (id === 'beanSheet' || id === 'beanFormSheet') return null;
    // The inline bag form only exists inside the bean detail sheet's painted
    // markup (renderBeanCard) and the fake DOM keeps innerHTML as
    // a plain string, so expose the element only once that markup is present —
    // otherwise a genuinely missing form stays observable (#1398).
    if (id.startsWith('newBagForm')) {
      const sheet = this.nodes.get('beanSheet');
      if (!sheet || !sheet.innerHTML.includes(`id="${id}"`)) return null;
      const el = new FakeElement(this);
      el.id = id;
      this.nodes.set(id, el);
      return el;
    }
    const el = new FakeElement(this);
    el.id = id;
    this.nodes.set(id, el);
    return el;
  }

  querySelector(): FakeElement | null { return null; }
  querySelectorAll(): FakeElement[] { return []; }
  contains(): boolean { return true; }

  addEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  removeEventListener(type: string, listener: Listener): void {
    const list = this.listeners.get(type);
    if (list) this.listeners.set(type, list.filter(entry => entry !== listener));
  }

  dispatch(type: string, event: FakeEvent = {}): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) {
      listener({ preventDefault: () => {}, ...event });
    }
  }
}

interface LibraryModule {
  openBeanForm: (bean?: unknown) => void;
  closeBeanForm: () => void;
  requestCloseBeanForm: () => boolean;
  discardBeanForm: () => void;
  saveBeanAddBag: () => Promise<void>;
  saveBeanNoBag: () => Promise<void>;
  saveBean: () => Promise<void>;
  openNewBagForm: (id: number, roastDate?: string) => void;
}

interface Bean {
  id: number;
  name: string;
  roaster: string;
  bags: unknown[];
  flavors: string[];
  roastDate?: string;
  roastLevel?: string;
  bestFromDays?: number;
  bestUntilDays?: number;
}

interface StateLike {
  coffeeLibrary: { beans: Bean[]; recipes: unknown[]; grinders: unknown[] };
  shots: unknown[];
  currentLang: string;
  beanEditId: number | null;
}

let doc: FakeDocument;
let library: LibraryModule;
let S: StateLike;
let showToast: ReturnType<typeof vi.fn>;

beforeEach(async () => {
  doc = new FakeDocument();
  showToast = mocks.toast;
  showToast.mockClear();
  g.document = doc;
  g.window = { matchMedia: () => ({ matches: false }), showToast };
  mocks.saveBean.mockReset();
  mocks.updateBeanBag.mockReset();
  mocks.toast.mockReset();
  vi.resetModules();
  ({ S } = (await import('../public-src/state/index.js')) as unknown as { S: StateLike });
  library = (await import('../public-src/views/library.js')) as unknown as LibraryModule;
  S.currentLang = 'en';
  S.shots = [];
  S.beanEditId = null;
  S.coffeeLibrary = { beans: [], recipes: [], grinders: [] };
});

// Rebuilds the inline home: #beanAddForm followed by the trigger row, as in
// index.html. Returns the form so the test can track where it is.
function setupHome(): { home: FakeElement; form: FakeElement } {
  const home = doc.createElement();
  home.id = 'libSectionBeans';
  const trigger = doc.createElement();
  trigger.className = 'lib-trigger-row';
  const form = doc.createElement();
  form.id = 'beanAddForm';
  home.appendChild(trigger);
  home.insertBefore(form, trigger);
  doc.register(home);
  doc.register(trigger);
  doc.register(form);
  doc.body.appendChild(home);
  return { home, form };
}

function addBean(): Bean {
  const bean: Bean = {
    id: 1,
    name: 'Yirgacheffe Chelelektu',
    roaster: 'Kaffee Braun',
    bags: [{ id: 1, stock_g: 250, consumedG: 0, remainingG: 250, current: true, roastDate: '2026-01-01' }],
    flavors: [],
  };
  S.coffeeLibrary.beans = [bean];
  return bean;
}

function find(className: string): FakeElement | null {
  return doc.body.querySelector(`.${className}`);
}

describe('bean form sheet (#1349)', () => {
  it('moves the form into the sheet, and puts it back on close', () => {
    const { home, form } = setupHome();
    library.openBeanForm();

    const host = doc.body.querySelector('#beanFormSheet');
    expect(host).not.toBeNull();
    expect(host?.classList.contains('open')).toBe(true);
    const body = host?.querySelector('.lib-form-sheet-body') ?? null;
    expect(body).not.toBeNull();
    expect(form.parentNode).toBe(body);
    expect(form.classList.contains('open')).toBe(true);

    library.closeBeanForm();

    expect(form.parentNode).toBe(home);
    expect(form.nextSibling?.className).toBe('lib-trigger-row');
    expect(host?.classList.contains('open')).toBe(false);
  });

  it('returns to the bean detail sheet when editing is cancelled', () => {
    setupHome();
    const bean = addBean();
    library.openBeanForm(bean);
    library.closeBeanForm();

    const sheet = doc.body.querySelector('#beanSheet');
    expect(sheet).not.toBeNull();
    expect(sheet?.innerHTML).toContain('Yirgacheffe Chelelektu');
  });

  it('"save and add bag" creates the bean and opens the new-bag form with the roast date', async () => {
    const { home, form } = setupHome();
    mocks.saveBean.mockResolvedValue({
      id: 7, name: 'New Bean', roaster: 'Kaffee Braun', bags: [], flavors: [],
    });

    library.openBeanForm();
    expect(form.parentNode).not.toBe(home);
    doc.getElementById('beanFormName')!.value = 'New Bean';
    doc.getElementById('beanFormRoastDate')!.value = '2026-03-04';

    // "Save and add bag" saves the bean and asks for its bag straight away (#1933).
    void library.saveBeanAddBag();

    await vi.waitFor(() => expect(mocks.saveBean).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(form.parentNode).toBe(home));

    expect(mocks.saveBean.mock.calls[0]?.[0]).toBeNull();
    expect(mocks.saveBean.mock.calls[0]?.[1]).toMatchObject({ name: 'New Bean', roastDate: '2026-03-04' });
    expect(S.coffeeLibrary.beans.some(b => b.id === 7)).toBe(true);

    const sheet = doc.body.querySelector('#beanSheet');
    expect(sheet).not.toBeNull();
    expect(sheet?.innerHTML).toContain('id="newBagForm7"');
    expect(doc.getElementById('newBagForm7')?.style.display).toBe('');
    expect(doc.getElementById('newBagRoastDate7')?.value).toBe('2026-03-04');
    // Only the weight and the batch number are left to type.
    expect(doc.getElementById('newBagStock7')?.value).toBe('');
    expect(doc.getElementById('newBagBatchNumber7')?.value).toBe('');
    expect(doc.activeElement).toBe(doc.getElementById('newBagStock7'));
  });

  it('"save without bag" does not open the new-bag form', async () => {
    const { home, form } = setupHome();
    mocks.saveBean.mockResolvedValue({
      id: 7, name: 'New Bean', roaster: 'Kaffee Braun', bags: [], flavors: [],
    });

    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'New Bean';
    doc.getElementById('beanFormRoastDate')!.value = '2026-03-04';

    await library.saveBeanNoBag();

    expect(mocks.saveBean).toHaveBeenCalledTimes(1);
    expect(form.parentNode).toBe(home);
    expect(doc.body.querySelector('#beanSheet')).toBeNull();
  });

  it('asks in the confirm dialog before discarding a dirty form, and Discard closes it (#2144)', async () => {
    const { home, form } = setupHome();
    library.openBeanForm();
    const host = doc.body.querySelector('#beanFormSheet');
    // The inline confirm bar is gone.
    expect(find('lib-form-confirm')).toBeNull();

    form.dispatch('input');
    // Asking: the sheet stays open, so a swipe must spring back.
    expect(library.requestCloseBeanForm()).toBe(false);
    expect(host?.classList.contains('open')).toBe(true);
    expect(form.parentNode).not.toBe(home);

    const dialog = find('guided-maint-overlay');
    expect(dialog).not.toBeNull();
    const { t } = (await import('../public-src/i18n.js')) as unknown as { t: (key: string) => string };
    expect(dialog!.querySelector('.settings-card-desc')?.textContent).toBe(t('lib_form_discard_q'));
    const discard = dialog!.querySelector('.btn--danger');
    expect(discard?.textContent).toBe(t('lib_form_discard'));

    discard!.dispatch('click');
    await vi.waitFor(() => expect(host?.classList.contains('open')).toBe(false));
    expect(form.parentNode).toBe(home);
    expect(find('guided-maint-overlay')).toBeNull();
  });

  it('Cancel in the dialog keeps the form open and still dirty (#2144)', async () => {
    const { home, form } = setupHome();
    library.openBeanForm();
    const host = doc.body.querySelector('#beanFormSheet');
    form.dispatch('input');
    library.requestCloseBeanForm();

    find('guided-maint-overlay')!.querySelector('.btn--quiet')!.dispatch('click');
    // Let the dialog's answer settle.
    await new Promise(resolve => setTimeout(resolve, 0));

    expect(find('guided-maint-overlay')).toBeNull();
    expect(host?.classList.contains('open')).toBe(true);
    expect(form.parentNode).not.toBe(home);
    // Still dirty: the next close asks again.
    expect(library.requestCloseBeanForm()).toBe(false);
    expect(find('guided-maint-overlay')).not.toBeNull();
  });

  it('a second close or Esc while asking opens no second dialog (#2144)', () => {
    const { form } = setupHome();
    library.openBeanForm();
    const host = doc.body.querySelector('#beanFormSheet');
    form.dispatch('input');

    expect(library.requestCloseBeanForm()).toBe(false);
    expect(library.requestCloseBeanForm()).toBe(false);
    expect(doc.body.querySelectorAll('.guided-maint-overlay')).toHaveLength(1);

    // Esc answers the dialog with "no"; the sheet's own Esc stays quiet.
    doc.dispatch('keydown', { key: 'Escape' });
    expect(doc.body.querySelectorAll('.guided-maint-overlay')).toHaveLength(0);
    expect(host?.classList.contains('open')).toBe(true);
  });

  it('the header close and the backdrop keep the dirty-aware close (#2144)', () => {
    setupHome();
    library.openBeanForm();
    expect(find('lib-sheet-close')?.getAttribute('data-action')).toBe('close-bean-form-sheet');
    expect(find('lib-sheet-backdrop')?.getAttribute('data-action')).toBe('close-bean-form-sheet');
  });

  it('closes an untouched form without asking', () => {
    const { home, form } = setupHome();
    library.openBeanForm();

    expect(library.requestCloseBeanForm()).toBe(true);

    expect(find('guided-maint-overlay')).toBeNull();
    expect(form.parentNode).toBe(home);
  });
});

describe('save and add bag (#1398)', () => {
  it('opens the freshly created bean sheet with its inline bag form visible', async () => {
    setupHome();
    doc.getElementById('beanFormName')!.value = 'New Bean';
    mocks.saveBean.mockResolvedValue({
      id: 7,
      name: 'New Bean',
      roaster: 'Kaffee Braun',
      bags: [{ id: 1, stock_g: 250, consumedG: 0, remainingG: 250, current: true, roastDate: '2026-01-01' }],
    });

    await library.saveBeanAddBag();

    const sheet = doc.body.querySelector('#beanSheet');
    expect(sheet).not.toBeNull();
    expect(sheet?.classList.contains('open')).toBe(true);
    expect(sheet?.innerHTML).toContain('id="newBagForm7"');
    const form = doc.getElementById('newBagForm7');
    expect(form).not.toBeNull();
    expect(form?.style.display).toBe('');
  });

  it('openNewBagForm tolerates a bag form that is not in the DOM', () => {
    expect(() => library.openNewBagForm(999)).not.toThrow();
  });

  it('adding a later bag passes no roast date and moves no focus', () => {
    setupHome();
    const form = doc.createElement();
    form.id = 'newBagForm7';
    form.style.display = 'none';
    doc.register(form);
    const date = doc.createElement();
    date.id = 'newBagRoastDate7';
    doc.register(date);

    // boot/delegation.ts's "open-new-bag" action calls openNewBagForm(id) with
    // no date: the form opens, but nothing is prefilled or focused (#1933).
    doc.activeElement = null;
    library.openNewBagForm(7);

    expect(form.style.display).toBe('');
    expect(date.value).toBe('');
    expect(doc.activeElement).toBeNull();
  });
});

describe('bean roast date follows the current bag (#1606)', () => {
  it('prefills the form with the current bag roast date, not the bean-level one', () => {
    setupHome();
    const bean = addBean();
    bean.roastDate = '2025-12-31';
    library.openBeanForm(bean);

    expect(doc.getElementById('beanFormRoastDate')!.value).toBe('2026-01-01');
  });

  it('editing without touching the roast date sends no roastDate', async () => {
    setupHome();
    const bean = addBean();
    bean.roastDate = '2025-12-31';
    mocks.saveBean.mockResolvedValue({
      id: 1, name: 'Renamed', roaster: 'Kaffee Braun', bags: bean.bags,
    });
    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';

    await library.saveBean();

    const payload = mocks.saveBean.mock.calls[0]?.[1] as Record<string, unknown>;
    expect('roastDate' in payload).toBe(false);
  });

  it('editing the roast date sends the new value', async () => {
    setupHome();
    const bean = addBean();
    bean.roastDate = '2025-12-31';
    mocks.saveBean.mockResolvedValue({
      id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun', bags: bean.bags,
    });
    library.openBeanForm(bean);
    doc.getElementById('beanFormRoastDate')!.value = '2026-02-02';

    await library.saveBean();

    const payload = mocks.saveBean.mock.calls[0]?.[1] as Record<string, unknown>;
    expect(payload.roastDate).toBe('2026-02-02');
  });
});

describe('bean autosave leaves the bag alone (#2018)', () => {
  const bagWithPrice = (price: number | null): unknown[] => [
    { id: 1, stock_g: 250, consumedG: 0, remainingG: 250, current: true, roastDate: '2026-01-01', price_eur: price },
  ];

  it('an edit save with an unchanged price makes no bag update call', async () => {
    setupHome();
    const bean = addBean();
    bean.bags = bagWithPrice(12.5);
    mocks.saveBean.mockResolvedValue({
      id: 1, name: 'Renamed', roaster: 'Kaffee Braun', bags: bagWithPrice(12.5), flavors: [],
    });
    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';

    await library.saveBean();

    expect(mocks.saveBean).toHaveBeenCalledTimes(1);
    expect(mocks.updateBeanBag).not.toHaveBeenCalled();
  });

  it('an edit save with a changed price updates the current bag once', async () => {
    setupHome();
    const bean = addBean();
    bean.bags = bagWithPrice(12.5);
    mocks.saveBean.mockResolvedValue({
      id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun', bags: bagWithPrice(12.5), flavors: [],
    });
    mocks.updateBeanBag.mockResolvedValue({
      id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun', bags: bagWithPrice(13), flavors: [],
    });
    library.openBeanForm(bean);
    doc.getElementById('beanFormPrice')!.value = '13';

    await library.saveBean();

    expect(mocks.updateBeanBag).toHaveBeenCalledTimes(1);
    const call = mocks.updateBeanBag.mock.calls[0] as unknown as [number, number, Record<string, unknown>];
    expect(call[0]).toBe(1);
    expect(call[1]).toBe(1);
    expect(call[2]?.price_eur).toBe(13);
  });
});

describe('a failed bag price update keeps the form unsaved (#2022)', () => {
  const bagWithPrice = (price: number | null): unknown[] => [
    { id: 1, stock_g: 250, consumedG: 0, remainingG: 250, current: true, roastDate: '2026-01-01', price_eur: price },
  ];

  it('shows the save error, returns no row and retries the bag update next time', async () => {
    const { home, form } = setupHome();
    const bean = addBean();
    bean.bags = bagWithPrice(12.5);
    mocks.saveBean.mockResolvedValue({
      id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun', bags: bagWithPrice(12.5), flavors: [],
    });
    // The bean itself saves; only the follow-up bag update fails.
    mocks.updateBeanBag
      .mockResolvedValueOnce(null)
      .mockResolvedValueOnce({
        id: 1, name: 'Yirgacheffe Chelelektu', roaster: 'Kaffee Braun', bags: bagWithPrice(13), flavors: [],
      });
    library.openBeanForm(bean);
    doc.getElementById('beanFormPrice')!.value = '13';

    await library.saveBean();

    // The sheet's own toast, not the window one the rejected save uses.
    expect(mocks.toast).toHaveBeenCalledWith('Error saving');
    expect(mocks.updateBeanBag).toHaveBeenCalledTimes(1);
    // The bean row the first request stored stays; the form counts as unsaved.
    expect(S.coffeeLibrary.beans).toHaveLength(1);
    expect(form.parentNode).not.toBe(home);

    await library.saveBean();

    expect(mocks.updateBeanBag).toHaveBeenCalledTimes(2);
    expect(form.parentNode).toBe(home);
  });
});

describe('double save guard (#1614 slice 4)', () => {
  it('ignores a second save while the first POST is still pending', async () => {
    setupHome();
    doc.getElementById('beanFormName')!.value = 'New Bean';

    let release!: (bean: Bean) => void;
    mocks.saveBean.mockImplementation(() => new Promise<Bean>(res => { release = res; }));

    const first = library.saveBeanNoBag();
    // Fired while the first request is still in flight: it must not POST again.
    const second = library.saveBeanNoBag();
    expect(mocks.saveBean).toHaveBeenCalledTimes(1);

    release({ id: 7, name: 'New Bean', roaster: 'Kaffee Braun', bags: [], flavors: [] });
    await first;
    await second;

    expect(mocks.saveBean).toHaveBeenCalledTimes(1);
  });
});

describe('edit autosave catch-up (#2016)', () => {
  it('saves once more after the in-flight save and still closes the form', async () => {
    const { home, form } = setupHome();
    // bindFormAutosave needs the actions row it puts its status into.
    const actions = doc.createElement();
    actions.className = 'lib-form-actions';
    form.appendChild(actions);
    const bean = addBean();
    const row = (name: string): Bean => ({ id: 1, name, roaster: 'Kaffee Braun', bags: bean.bags, flavors: [] });
    const releases: ((bean: Bean) => void)[] = [];
    mocks.saveBean.mockImplementation(() => new Promise<Bean>(res => { releases.push(res); }));

    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';

    // The user clicks Save, then types. The autosave finds the save in flight
    // and must queue one catch-up save instead of dropping the keystroke.
    const buttonSave = library.saveBean();
    form.dispatch('change', { target: { type: 'text' } });
    expect(mocks.saveBean).toHaveBeenCalledTimes(1);

    releases[0]!(row('Renamed'));
    await buttonSave;

    // Both requests are still open here, which is exactly when a catch-up save
    // that shares the row with the button path would strand the form: the
    // button save has to close it on its own result, not on shared state.
    await vi.waitFor(() => expect(form.parentNode).toBe(home));
    expect(S.coffeeLibrary.beans[0]?.name).toBe('Renamed');

    await vi.waitFor(() => expect(mocks.saveBean).toHaveBeenCalledTimes(2));
    releases[1]!(row('Renamed'));
    await vi.waitFor(() => expect(releases).toHaveLength(2));
    // The late catch-up must not reopen the form or start a third save.
    expect(form.parentNode).toBe(home);
    expect(mocks.saveBean).toHaveBeenCalledTimes(2);
  });
});

describe('rejected save shows an error (#1761)', () => {
  const saveButtonIds = ['saveBeanBtn', 'saveBeanNoBagBtn', 'saveBeanAddBagBtn'];

  function expectSaveButtonsEnabled(): void {
    for (const id of saveButtonIds) {
      expect(doc.getElementById(id)?.disabled).toBe(false);
    }
  }

  it('create: shows the server message and keeps the form and its values', async () => {
    const { home, form } = setupHome();
    mocks.saveBean.mockRejectedValue(new Error('name required'));

    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'Rejected Bean';
    void library.saveBeanAddBag();

    await vi.waitFor(() => expect(showToast).toHaveBeenCalledTimes(1));

    expect(showToast.mock.calls[0]?.[0]).toContain('name required');
    expect(form.parentNode).not.toBe(home);
    expect(doc.body.querySelector('#beanFormSheet')?.classList.contains('open')).toBe(true);
    expect(doc.getElementById('beanFormName')!.value).toBe('Rejected Bean');
    expect(S.coffeeLibrary.beans).toHaveLength(0);
    expectSaveButtonsEnabled();
  });

  it('edit: falls back to the HTTP status and leaves the bean unchanged', async () => {
    setupHome();
    const bean = addBean();
    mocks.saveBean.mockRejectedValue(new Error('HTTP 500'));

    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';
    void library.saveBean();

    await vi.waitFor(() => expect(showToast).toHaveBeenCalledTimes(1));

    expect(showToast.mock.calls[0]?.[0]).toContain('HTTP 500');
    expect(doc.body.querySelector('#beanFormSheet')?.classList.contains('open')).toBe(true);
    expect(doc.getElementById('beanFormName')!.value).toBe('Renamed');
    expect(S.coffeeLibrary.beans).toHaveLength(1);
    expect(S.coffeeLibrary.beans[0]?.name).toBe('Yirgacheffe Chelelektu');
    expectSaveButtonsEnabled();
  });
});

// #1977: the bean form carries the roast level and the optional "best for use"
// window. The window is both-or-none and ascending; the hint shows what the
// chosen level will do when the window is left empty.
describe('roast level and best for use (#1977)', () => {
  it('prefills the level and the optional window, and hints with the level suggestion', async () => {
    setupHome();
    const bean = addBean();
    bean.roastLevel = 'light';
    bean.bestFromDays = 8;
    bean.bestUntilDays = 12;
    library.openBeanForm(bean);

    expect(doc.getElementById('beanFormRoastLevel')!.value).toBe('light');
    expect(doc.getElementById('beanFormBestFrom')!.value).toBe('8');
    expect(doc.getElementById('beanFormBestUntil')!.value).toBe('12');
    // Light's built-in peak window (21–45), as the server resolves it, is what
    // leaving the fields empty means.
    await vi.waitFor(() => expect(doc.getElementById('beanFormBestHint')!.textContent).toContain('45'));
    expect(mocks.getFreshness).toHaveBeenCalledWith({ level: 'light' });
    const hint = doc.getElementById('beanFormBestHint')!.textContent;
    expect(hint).toContain('21');
    expect(hint).toContain('45');
  });

  it('sends the level and both bounds with the payload', async () => {
    setupHome();
    const bean = addBean();
    mocks.saveBean.mockResolvedValue({
      id: 1, name: bean.name, roaster: bean.roaster, bags: bean.bags, flavors: [],
    });
    library.openBeanForm(bean);
    doc.getElementById('beanFormRoastLevel')!.value = 'dark';
    doc.getElementById('beanFormBestFrom')!.value = '4';
    doc.getElementById('beanFormBestUntil')!.value = '10';

    await library.saveBean();

    const payload = mocks.saveBean.mock.calls[0]?.[1] as Record<string, unknown>;
    expect(payload.roastLevel).toBe('dark');
    expect(payload.bestFromDays).toBe(4);
    expect(payload.bestUntilDays).toBe(10);
  });

  it('updates the hint when the roast level changes in the form', async () => {
    const { form } = setupHome();
    library.openBeanForm(addBean());
    doc.getElementById('beanFormRoastLevel')!.value = 'dark';

    form.dispatch('change', { target: { id: 'beanFormRoastLevel' } });

    // Dark's peak window, as the server resolves the Settings card's set.
    await vi.waitFor(() => expect(doc.getElementById('beanFormBestHint')!.textContent).toContain('18'));
    expect(mocks.getFreshness).toHaveBeenCalledWith({ level: 'dark' });
    const hint = doc.getElementById('beanFormBestHint')!.textContent;
    expect(hint).toContain('8');
    expect(hint).toContain('18');
  });

  it('stays quiet while only one bound is typed, so autosave does not scold mid-entry', () => {
    const { form } = setupHome();
    // bindFormAutosave only binds a form that has the action row it writes into.
    const actions = doc.createElement();
    actions.className = 'lib-form-actions';
    form.appendChild(actions);
    library.openBeanForm(addBean());
    doc.getElementById('beanFormBestFrom')!.value = '8';

    form.dispatch('change', { target: { type: 'number' } });

    // Nothing is saved or flagged yet; the empty second bound is still on its way.
    expect(mocks.saveBean).not.toHaveBeenCalled();
    expect(showToast).not.toHaveBeenCalled();
    expect(doc.getElementById('beanFormBestFrom')!.getAttribute('aria-invalid')).toBeNull();
    expect(doc.getElementById('beanFormBestUntil')!.getAttribute('aria-invalid')).toBeNull();
  });

  it('points at the empty bound when the create Save is clicked', async () => {
    setupHome();
    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'New Bean';
    doc.getElementById('beanFormBestFrom')!.value = '8';

    await library.saveBean();

    expect(mocks.saveBean).not.toHaveBeenCalled();
    expect(doc.getElementById('beanFormBestUntil')!.getAttribute('aria-invalid')).toBe('true');
  });

  it('refuses a lone or inverted bound at the field, without calling the API', async () => {
    setupHome();
    const bean = addBean();
    library.openBeanForm(bean);
    doc.getElementById('beanFormBestFrom')!.value = '12';
    doc.getElementById('beanFormBestUntil')!.value = '8';

    await library.saveBean();

    expect(mocks.saveBean).not.toHaveBeenCalled();
    // A field error, not a toast autosave would repeat on every change (#1962).
    expect(showToast).not.toHaveBeenCalled();
    expect(doc.getElementById('beanFormBestFrom')!.getAttribute('aria-invalid')).toBe('true');
    expect(doc.getElementById('beanFormBestUntil')!.getAttribute('aria-invalid')).toBe('true');
    // The form stays open with the user's input intact.
    expect(doc.body.querySelector('#beanFormSheet')?.classList.contains('open')).toBe(true);
    expect(doc.getElementById('beanFormBestFrom')!.value).toBe('12');
  });
});

// #2277: a rejected bean save that names a field is marked there instead of
// in a toast; #2307: the rare fields stay folded unless the bean uses one.
describe('bean values Go refuses are marked at the field (#2277) and rare fields fold (#2307)', () => {
  // ApiError is imported per test, inside the module registry the test's
  // vi.resetModules() rebuilt: a top-level import would be another instance
  // and `instanceof` in the form would miss it.
  async function apiError(message: string, code?: string): Promise<Error> {
    const { ApiError } = await import('../public-src/api/fetch.js');
    return code === undefined ? new ApiError(message) : new ApiError(message, code);
  }

  const fold = (): boolean | undefined =>
    (doc.getElementById('beanFormMore') as unknown as { open?: boolean }).open;

  it('create: marks the brew temperature with its range and shows no toast', async () => {
    setupHome();
    mocks.saveBean.mockRejectedValue(await apiError('invalid brewTempC', 'brew_temp_range'));
    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'Hot Bean';
    const temp = doc.getElementById('beanFormBrewTemp')!;
    temp.setAttribute('min', '80');
    temp.setAttribute('max', '100');
    temp.value = '120';

    await library.saveBeanAddBag();

    expect(temp.getAttribute('aria-invalid')).toBe('true');
    expect(doc.getElementById('beanFormBrewTempError')!.textContent).toBe('Enter a value from 80 to 100.');
    // Autosave would repeat a toast on every change, so the answer stays at the field.
    expect(showToast).not.toHaveBeenCalled();
    // The form keeps the user's input and stays open.
    expect(doc.body.querySelector('#beanFormSheet')?.classList.contains('open')).toBe(true);
    expect(temp.value).toBe('120');
  });

  it('edit: a refused ratio is marked at the field and the bean row stays as it was', async () => {
    setupHome();
    const bean = addBean();
    mocks.saveBean.mockRejectedValue(await apiError('invalid brewRatio', 'brew_ratio_format'));
    library.openBeanForm(bean);
    doc.getElementById('beanFormBrewRatio')!.value = 'abc';

    await library.saveBean();

    const ratio = doc.getElementById('beanFormBrewRatio')!;
    expect(ratio.getAttribute('aria-invalid')).toBe('true');
    expect(doc.getElementById('beanFormBrewRatioError')!.textContent).toBe('Enter the ratio as 1:N, for example 1:2.2, at most 1:30.');
    expect(showToast).not.toHaveBeenCalled();
    expect(ratio.value).toBe('abc');
    // A rejected edit leaves the row in the list untouched.
    expect(S.coffeeLibrary.beans).toHaveLength(1);
    expect(S.coffeeLibrary.beans[0]?.name).toBe('Yirgacheffe Chelelektu');
    expect(doc.body.querySelector('#beanFormSheet')?.classList.contains('open')).toBe(true);
  });

  it('an error without a field code still shows the toast', async () => {
    setupHome();
    mocks.saveBean.mockRejectedValue(await apiError('boom'));
    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'Boom Bean';

    await library.saveBeanAddBag();

    expect(showToast).toHaveBeenCalledTimes(1);
    expect(showToast.mock.calls[0]?.[0]).toContain('boom');
  });

  it('reopening the form clears the last field mark', async () => {
    setupHome();
    mocks.saveBean.mockRejectedValue(await apiError('invalid brewTempC', 'brew_temp_range'));
    library.openBeanForm();
    doc.getElementById('beanFormName')!.value = 'Hot Bean';
    const temp = doc.getElementById('beanFormBrewTemp')!;
    temp.setAttribute('min', '80');
    temp.setAttribute('max', '100');
    temp.value = '120';

    await library.saveBeanAddBag();
    expect(temp.getAttribute('aria-invalid')).toBe('true');

    // The next bean must not open with the previous save's error.
    library.openBeanForm(addBean());

    expect(temp.getAttribute('aria-invalid')).toBeNull();
    expect(doc.getElementById('beanFormBrewTempError')!.textContent).toBe('');
  });

  it('More details starts folded when creating and opens on an edit that uses a rare field', () => {
    setupHome();

    library.openBeanForm();
    expect(fold()).toBe(false);

    // An edit without a rare value also starts folded.
    library.openBeanForm(addBean());
    expect(fold()).toBe(false);

    // Any value under the fold opens it again.
    library.openBeanForm({ ...addBean(), brewRatio: '1:2' });
    expect(fold()).toBe(true);

    // The category counts once it is not the default.
    library.openBeanForm({ ...addBean(), category: 'speciality' });
    expect(fold()).toBe(true);
  });

  it('the index page folds the rare fields under More details', () => {
    const index = readSrc('index.html');
    const moreStart = index.indexOf('id="beanFormMore"');
    const more = index.slice(moreStart, index.indexOf('</details>', moreStart));
    expect(more).toContain('data-i18n="bean_more_details"');
    for (const id of [
      'beanFormSpecies', 'beanFormCategory', 'beanFormRegion', 'beanFormBestFrom', 'beanFormAltitude',
      'beanFormImporter', 'beanFormHarvest', 'beanFormPrice', 'beanFormProducer', 'beanFormCertification',
      'beanFormBrewTemp', 'beanFormBrewRatio', 'beanFormBrewTime', 'beanFormBrewNotes',
    ]) {
      expect(more, id).toContain(`id="${id}"`);
    }
    // The common fields stay above the fold.
    const core = index.slice(index.indexOf('id="beanAddForm"'), moreStart);
    for (const id of [
      'beanFormName', 'beanFormRoaster', 'beanFormRoastDate', 'beanFormOrigin',
      'beanFormRoastLevel', 'beanFormFlavorInput', 'beanFormDecaf',
    ]) {
      expect(core, id).toContain(`id="${id}"`);
    }
  });
});

// #2098: the sheet bar carries the lasting autosave state while editing, in
// the bar's action slot.
describe('bean sheet autosave state (#2098)', () => {
  function formWithActions(): FakeElement {
    const { form } = setupHome();
    // bindFormAutosave needs the actions row it puts its status into.
    const actions = doc.createElement();
    actions.className = 'lib-form-actions';
    form.appendChild(actions);
    return form;
  }

  it('the bar has no Save, neither when editing nor when creating (#2135)', () => {
    setupHome();
    const bean = addBean();

    library.openBeanForm(bean);
    expect(find('lib-sheet-save')).toBeNull();

    library.closeBeanForm();
    library.openBeanForm();
    expect(find('lib-sheet-save')).toBeNull();
  });

  it('editing still shows no save button in the form either (#2135)', () => {
    setupHome();
    library.openBeanForm(addBean());

    expect(find('lib-form-sheet')?.classList.contains('is-editing')).toBe(true);
    for (const id of ['saveBeanBtn', 'saveBeanNoBagBtn', 'saveBeanAddBagBtn']) {
      expect(doc.getElementById(id)?.style.display, id).toBe('none');
    }
  });

  it('a committed change shows a lasting Saved in the sheet bar', async () => {
    const form = formWithActions();
    const bean = addBean();
    mocks.saveBean.mockResolvedValue({
      id: bean.id, name: 'Renamed', roaster: bean.roaster, bags: bean.bags, flavors: [],
    });

    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';
    form.dispatch('change', { target: { type: 'text' } });

    const status = find('autosave-status')!;
    expect(status.parentNode?.className).toBe('lib-sheet-bar-actions');
    await vi.waitFor(() => expect(status.innerHTML).toContain('Saved'));
    expect(status.classList.contains('visible')).toBe(true);
  });

  it('a failed autosave says Not saved in the bar', async () => {
    const form = formWithActions();
    mocks.saveBean.mockRejectedValue(new Error('HTTP 500'));

    library.openBeanForm(addBean());
    doc.getElementById('beanFormName')!.value = 'Renamed';
    form.dispatch('change', { target: { type: 'text' } });

    const status = find('autosave-status')!;
    await vi.waitFor(() => expect(status.innerHTML).toBe('Not saved'));
    expect(status.classList.contains('visible')).toBe(true);
    expect(status.classList.contains('failed')).toBe(true);
    expect(showToast).toHaveBeenCalledTimes(1);
  });

  it('reopening clears the last entry\'s state', async () => {
    const form = formWithActions();
    const bean = addBean();
    mocks.saveBean.mockResolvedValue({
      id: bean.id, name: 'Renamed', roaster: bean.roaster, bags: bean.bags, flavors: [],
    });

    library.openBeanForm(bean);
    doc.getElementById('beanFormName')!.value = 'Renamed';
    form.dispatch('change', { target: { type: 'text' } });
    const status = find('autosave-status')!;
    await vi.waitFor(() => expect(status.classList.contains('visible')).toBe(true));

    library.closeBeanForm();
    library.openBeanForm(bean);

    expect(status.classList.contains('visible')).toBe(false);
    expect(status.classList.contains('failed')).toBe(false);
    expect(status.innerHTML).toBe('');
  });
});

// #2144: the source files are only read, never imported.
const SRC = join(dirname(fileURLToPath(import.meta.url)), '..', 'public-src');
const readSrc = (rel: string): string => readFileSync(join(SRC, rel), 'utf8');

// The declarations of every style.css rule with exactly this selector.
function cssDecls(selector: string): Record<string, string> {
  const decls: Record<string, string> = {};
  postcss.parse(readSrc('style.css')).walkRules((rule) => {
    if (rule.selector !== selector) return;
    rule.walkDecls((decl) => { decls[decl.prop] = decl.value; });
  });
  return decls;
}

describe('new-bean form: save row in view, no extra Cancel (#2144)', () => {
  it('the form row holds the two saves and no Cancel', () => {
    const index = readSrc('index.html');
    const form = index.slice(index.indexOf('id="beanAddForm"'), index.indexOf('id="beanAddTrigger"'));
    expect(form).toContain('id="saveBeanNoBagBtn"');
    expect(form).toContain('id="saveBeanAddBagBtn"');
    expect(form).not.toContain('closeBeanFormBtn');
    expect(form).not.toContain('data-i18n="lib_cancel"');
    expect(readSrc('boot/library.ts')).not.toContain('closeBeanFormBtn');
  });

  it('pins the create row to the sheet bottom and keeps hiding it while editing', () => {
    expect(cssDecls('.lib-form-sheet .lib-form-actions')).toMatchObject({ position: 'sticky', bottom: '0' });
    const creating = cssDecls('.lib-form-sheet:not(.is-editing)');
    expect(creating['padding-bottom']).toBe('0');
    expect(creating['scroll-padding-bottom']).toContain('safe-area-inset-bottom');
    expect(cssDecls('.lib-form-sheet.is-editing .lib-form-actions')).toMatchObject({ display: 'none' });
    // The inline confirm bar's rules left with the bar.
    expect(readSrc('style.css')).not.toContain('lib-form-confirm');
  });

  it('creating shows the two saves in the row', () => {
    setupHome();
    library.openBeanForm();

    expect(find('lib-form-sheet')?.classList.contains('is-editing')).toBe(false);
    expect(doc.getElementById('saveBeanNoBagBtn')?.style.display).toBe('');
    expect(doc.getElementById('saveBeanAddBagBtn')?.style.display).toBe('');
    expect(doc.getElementById('saveBeanBtn')?.style.display).toBe('none');
  });
});
