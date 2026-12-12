import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

// #1625 slice 5: trashing the open shot must open a neighbour of that shot, not
// jump to the oldest shot of the whole history. The real view's side effects
// (sidebar re-render, chart update, trash list reload) are not under test, so
// they are stubbed: updateView() is held at its first `await` by a never-
// settling ensureCurves(), which keeps it away from the DOM entirely.

// #1716: trashShot() now shows an Undo toast; there is no document here.
vi.mock('../public-src/components/toast.js', () => ({ showToast: vi.fn() }));

vi.mock('../public-src/components/sidebar.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/components/sidebar.js')>()),
  renderSidebar: vi.fn(),
}));

vi.mock('../public-src/shot-curves.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/shot-curves.js')>()),
  ensureCurves: () => new Promise<void>(() => {}),
}));

vi.mock('../public-src/api/shots.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/shots.js')>()),
  sendShotToTrash: vi.fn(() => Promise.resolve({ ok: true, text: () => Promise.resolve('') } as Response)),
  listShots: vi.fn(() => Promise.resolve({ ok: false, status: 500 } as Response)),
}));

const g = globalThis as unknown as Record<string, unknown>;
const store: Record<string, string> = {};
g.localStorage ??= {
  getItem: (k: string) => store[k] ?? null,
  setItem: (k: string, v: string) => { store[k] = v; },
  removeItem: (k: string) => { delete store[k]; },
};

const { S } = await import('../public-src/state/index.js');
const { trashShot, renderTrash } = await import('../public-src/views/shots/index.js');

// S.shots is oldest-first: index 0 is the oldest shot of the history.
function setShots(ids: number[]): void {
  S.shots = ids.map(id => ({ id, timestamp: id, annotation: {} }));
  S.allShots = S.shots;
}

describe('trashing the open shot selects a neighbour (#1625)', () => {
  beforeEach(() => {
    S.compareShotId = null;
  });

  it('opens the next newer shot when the open middle shot is trashed', async () => {
    setShots([10, 20, 30]); // 10 oldest … 30 newest
    S.primaryShotId = 20;

    await trashShot(20);

    expect(S.primaryShotId).toBe(30);
    expect(S.shots.map(s => s.id)).toEqual([10, 30]);
  });

  it('opens the next older shot when the open newest shot is trashed', async () => {
    setShots([10, 20, 30]);
    S.primaryShotId = 30;

    await trashShot(30);

    expect(S.primaryShotId).toBe(20);
    expect(S.shots.map(s => s.id)).toEqual([10, 20]);
  });
});

// #2268: a trash row shows the machine's shot number and the days left that
// the server sends; it never computes a countdown itself. renderTrash only
// needs the three trash elements and createElement, so a stub document is
// enough.
describe('trash rows (#2268)', () => {
  let rows: { className: string; innerHTML: string }[] = [];
  let savedTrashedShots: typeof S.trashedShots = [];

  beforeEach(() => {
    rows = [];
    savedTrashedShots = S.trashedShots;
    const el = () => ({ style: {}, textContent: '', innerHTML: '', appendChild: (r: { className: string; innerHTML: string }) => { rows.push(r); } });
    const els: Record<string, unknown> = { 'trash-section': el(), 'trash-count': el(), 'trash-list': el() };
    g.document = {
      getElementById: (id: string) => els[id] ?? null,
      createElement: () => ({ className: '', innerHTML: '' }),
    };
    S.currentLang = 'en';
  });

  afterEach(() => {
    delete g.document;
    S.trashedShots = savedTrashedShots;
    S.currentLang = 'en';
  });

  it('shows the machine shot number and the server days left', () => {
    S.trashedShots = [
      { id: 20000036, nativeId: 36, machineId: 2, timestamp: 1, profileName: 'Blooming', daysLeft: 30, annotation: {} },
      { id: 5, nativeId: 5, timestamp: 2, daysLeft: 1, annotation: {} },
    ];

    renderTrash();

    const [first, second] = rows.map(r => String(r.innerHTML));
    expect(rows.map(r => r.className)).toEqual(['trash-item', 'trash-item']);
    expect(first).toContain('<div class="trash-item-name">Blooming</div>');
    expect(first).toContain('<div class="trash-item-days">Shot 36 · deleted in 30 days</div>');
    expect(first).toContain('data-id="20000036"');
    expect(second).toContain('<div class="trash-item-name">Shot 5</div>');
    expect(second).toContain('<div class="trash-item-days">Shot 5 · deleted in 1 day</div>');
    expect(second).toContain('data-id="5"');
    expect(rows.map(r => String(r.innerHTML)).join('')).not.toContain('NaN');
  });

  it('prints the days left in the chosen language', () => {
    S.currentLang = 'de';
    S.trashedShots = [{ id: 20000036, nativeId: 36, timestamp: 1, daysLeft: 30, annotation: {} }];

    renderTrash();

    expect(String(rows[0]?.innerHTML)).toContain('<div class="trash-item-days">Shot 36 · wird in 30 Tagen gelöscht</div>');
  });

  it('shows only the number when the server sends no days left', () => {
    S.trashedShots = [{ id: 7, nativeId: 7, timestamp: 1, annotation: {} }];

    renderTrash();

    expect(String(rows[0]?.innerHTML)).toContain('<div class="trash-item-days">Shot 7</div>');
  });
});
