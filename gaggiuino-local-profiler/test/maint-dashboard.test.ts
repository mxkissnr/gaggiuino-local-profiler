import { describe, it, expect, beforeAll, beforeEach } from 'vitest';

// maintenance.ts pulls in state/index.ts (localStorage/navigator at module load)
// and i18n.ts — neither is available in the plain Node test environment, so
// stub the minimum before importing, same approach as best-grind-combo.test.ts.
type MaintView = typeof import('../public-src/views/maintenance.js');
type MaintTileFixture = Parameters<MaintView['_pickNextDueTile']>[0][number];
let _normalizeMaintTiles: MaintView['_normalizeMaintTiles'];
let _pickNextDueTile: MaintView['_pickNextDueTile'];
let _partitionTiles: MaintView['_partitionTiles'];
let _maintLogTaskOptions: MaintView['_maintLogTaskOptions'];
let _maintVerdictState: MaintView['_maintVerdictState'];
let _maintVerdictHtml: MaintView['_maintVerdictHtml'];
let _maintCountText: MaintView['_maintCountText'];
let isAutoSynced: MaintView['isAutoSynced'];
let renderMaintenanceDashboard: MaintView['renderMaintenanceDashboard'];
let _maintRowHtml: MaintView['_maintRowHtml'];
let renderMaintLog: MaintView['renderMaintLog'];
let S: typeof import('../public-src/state/index.js').S;

beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en' },
    configurable: true, writable: true,
  });
  ({ _normalizeMaintTiles, _pickNextDueTile, _partitionTiles, _maintLogTaskOptions, _maintVerdictState,
     _maintVerdictHtml, _maintCountText, isAutoSynced, _maintRowHtml, renderMaintLog,
     renderMaintenanceDashboard } = await import('../public-src/views/maintenance.js'));
  ({ S } = await import('../public-src/state/index.js'));
});

beforeEach(() => { S.currentLang = 'en'; });

interface MaintTaskFixture {
  status: string;
  pct: number;
  daysSince: number | null;
  shotsSince: number;
  threshold_shots: number | null;
  threshold_days: number | null;
}
interface MaintTaskOverrides {
  daysSince?: number | null;
  shotsSince?: number;
  threshold_shots?: number | null;
  threshold_days?: number | null;
  threshold_g?: number | null;
  gramsSince?: number | null;
  machineSyncedAt?: string | number | null;
  lastDate?: string | null;
  grinderName?: string | null;
  disabled?: boolean;
  label?: string | null;
  global?: boolean;
}
const task = (status: string, overrides: MaintTaskOverrides = {}): MaintTaskFixture => ({
  status, pct: status === 'ok' ? 0.2 : status === 'soon' ? 0.85 : 1,
  daysSince: null, shotsSince: 0, threshold_shots: null, threshold_days: null,
  ...overrides,
});

describe('_normalizeMaintTiles (#393)', () => {
  it('flattens a single-machine flat response into tiles, tagging global tasks', () => {
    const data = {
      descaling: task('due', { threshold_shots: 200, shotsSince: 210 }),
      backflush: task('ok', { threshold_shots: 20, shotsSince: 5 }),
      waterfilter: task('ok', { threshold_days: 90, daysSince: 10, global: true }),
      grinder_1: task('never', { grinderName: 'Niche Zero', global: true }),
    };
    const tiles = _normalizeMaintTiles(data, 1);
    expect(tiles).toHaveLength(4);
    expect(tiles.every(t => t.machineId === 1)).toBe(true);
    expect(tiles.find(t => t.task === 'descaling')!.isGlobal).toBe(false);
    expect(tiles.find(t => t.task === 'waterfilter')!.isGlobal).toBe(true);
    expect(tiles.find(t => t.task === 'grinder_1')!.isGlobal).toBe(true);
    // Single-machine scope never shows a per-machine name tag (nothing to
    // disambiguate against) — only the "shared" tag on global tasks.
    expect(tiles.every(t => t.showMachineTag === false)).toBe(true);
  });

  it('flattens the grouped "all machines" shape (#392) into one tile list, deduping global tasks', () => {
    const data = {
      all: true,
      machines: [
        { machineId: 1, machineName: 'Gaggiuino', tasks: { descaling: task('due', { threshold_shots: 200, shotsSince: 210 }) } },
        { machineId: 2, machineName: 'GaggiMate Sim', tasks: { descaling: task('never') } },
      ],
      global: { waterfilter: task('ok', { threshold_days: 90, daysSince: 10 }) },
    };
    const tiles = _normalizeMaintTiles(data, 'all');
    expect(tiles).toHaveLength(3); // 2 per-machine + 1 global, not duplicated per machine
    const descalingTiles = tiles.filter(t => t.task === 'descaling');
    expect(descalingTiles).toHaveLength(2);
    expect(descalingTiles.map(t => t.machineId).sort()).toEqual([1, 2]);
    const waterfilterTiles = tiles.filter(t => t.task === 'waterfilter');
    expect(waterfilterTiles).toHaveLength(1);
    expect(waterfilterTiles[0]?.isGlobal).toBe(true);
    // Global tile still needs a concrete machineId for its own done/threshold
    // writes (the backend ignores it for global tasks, but the URL needs one).
    expect(waterfilterTiles[0]?.machineId).toBe(1);
  });
});

describe('_pickNextDueTile (#393 — "Als Nächstes" banner target)', () => {
  it('returns null when nothing is due or never-done', () => {
    const tiles = [
      { task: 'backflush', d: task('ok') },
      { task: 'waterfilter', d: task('soon') },
    ] as unknown as MaintTileFixture[];
    expect(_pickNextDueTile(tiles)).toBeNull();
  });

  it('picks the tile with the largest shots-overage among due tasks', () => {
    const tiles = [
      { task: 'backflush', d: task('due', { threshold_shots: 20, shotsSince: 23 }) }, // 3 over
      { task: 'descaling', d: task('due', { threshold_shots: 200, shotsSince: 178 }) }, // not actually over (pct<1 in reality, but status forced here)
      { task: 'grouphead', d: task('due', { threshold_days: 180, daysSince: 200 }) }, // 20 over
    ] as unknown as MaintTileFixture[];
    const picked = _pickNextDueTile(tiles);
    expect(picked!.task).toBe('grouphead');
  });

  it('skips a paused tile even when it carries the highest progress', () => {
    const tiles = [
      { task: 'paused-task', d: task('paused', { threshold_shots: 20, shotsSince: 40 }) },
      { task: 'backflush', d: task('due', { threshold_shots: 20, shotsSince: 23 }) },
    ] as unknown as MaintTileFixture[];
    expect(_pickNextDueTile(tiles)!.task).toBe('backflush');
  });

  it('treats a never-done task\'s total shot count as its overage, so an established machine\'s never-cleaned task outranks a barely-overdue one', () => {
    const tiles = [
      { task: 'backflush', d: task('due', { threshold_shots: 20, shotsSince: 22 }) }, // 2 over
      { task: 'descaling', d: task('never', { shotsSince: 500 }) },
    ] as unknown as MaintTileFixture[];
    const picked = _pickNextDueTile(tiles);
    expect(picked!.task).toBe('descaling');
  });
});

// #: dashboard-vs-log mismatch bug report — the manual log-entry form's task
// dropdown must offer exactly the tasks the dashboard cards show (custom
// labels, grinder names, never a disabled task), not just MAINT_META's 5
// static keys.
describe('_maintLogTaskOptions', () => {
  it('resolves custom and grinder task names the same way the dashboard cards do', () => {
    const tiles = [
      { task: 'descaling', d: task('due') },
      { task: 'grinder_1', d: task('never', { grinderName: 'Niche Zero' }) },
      { task: 'custom_ruckspulen', d: task('ok', { label: 'Rückspülen mit Reiniger' }) },
    ] as unknown as MaintTileFixture[];
    const options = _maintLogTaskOptions(tiles);
    expect(options).toEqual([
      { task: 'descaling', label: expect.any(String) as string },
      { task: 'grinder_1', label: 'Niche Zero' },
      { task: 'custom_ruckspulen', label: 'Rückspülen mit Reiniger' },
    ]);
  });

  it('excludes disabled tasks (via _partitionTiles, which callers run first)', () => {
    const allTiles = [
      { task: 'descaling', d: task('due') },
      { task: 'backflush', d: { ...task('ok'), disabled: true } },
    ] as unknown as MaintTileFixture[];
    const { active } = _partitionTiles(allTiles);
    const options = _maintLogTaskOptions(active);
    expect(options.map(o => o.task)).toEqual(['descaling']);
  });

  it('dedups a task that appears once per machine under "all" scope to a single option', () => {
    const tiles = [
      { task: 'descaling', machineId: 1, d: task('due') },
      { task: 'descaling', machineId: 2, d: task('ok') },
    ] as unknown as MaintTileFixture[];
    const options = _maintLogTaskOptions(tiles);
    expect(options).toHaveLength(1);
  });
});

// #1923: the task no longer expands its own detail panel — the whole row is
// one button that opens the shared popover / bottom sheet
// (views/maintenance-sheet.ts). A row that kept the old .detail markup would
// show the interval twice, so pin the new shape: one button carrying the
// tile's task and machine, and no inline mode segment, threshold input or
// done/disable/delete buttons.
interface FakeEl {
  innerHTML: string;
  className: string;
  style: { display: string };
  children: FakeEl[];
  appendChild: (child: FakeEl) => void;
}

function fakeEl(): FakeEl {
  const el: FakeEl = {
    innerHTML: '', className: '', style: { display: '' }, children: [],
    appendChild: (child) => { el.children.push(child); },
  };
  return el;
}

describe('maintenance task rows (#1923)', () => {
  const ids = ['maint-cards', 'maintScopeSeg', 'maintScopeHint', 'maintGrid',
               'maintCustomSection', 'maintDisabledSection'];
  let els: Map<string, FakeEl>;

  beforeEach(() => {
    els = new Map(ids.map(id => [id, fakeEl()]));
    (globalThis as unknown as Record<string, unknown>).document = {
      getElementById: (id: string) => els.get(id) ?? null,
      createElement: () => fakeEl(),
    };
  });

  function renderOne(name: string, overrides: MaintTaskOverrides = {}): string {
    const data = { [name]: task('ok', overrides) };
    renderMaintenanceDashboard(data, 1);
    return els.get('maintGrid')!.innerHTML;
  }

  it('renders one row button that opens the task sheet for that tile', () => {
    const html = renderOne('backflush', { threshold_shots: 40, shotsSince: 12 });

    expect(html).toContain('class="maint-row status-ok"');
    expect(html).toContain('data-action="open-maint-task"');
    expect(html).toContain('data-task="backflush"');
    expect(html).toContain('data-machine-id="1"');
    expect((html.match(/data-action="open-maint-task"/g) || []).length).toBe(1);
  });

  it('says how long ago a task without an interval was done', () => {
    const html = renderOne('custom_hose', { daysSince: 4, lastDate: '2026-01-01T00:00:00.000Z' });
    expect(html).toContain('4 Days');
    expect(html).not.toContain('Never done');
  });

  it('leaves no inline interval, threshold, done or disable markup on the row', () => {
    const html = renderOne('backflush', { threshold_shots: 40, shotsSince: 12 });

    expect(html).not.toContain('toggle-maint-detail');
    expect(html).not.toContain('class="detail"');
    expect(html).not.toContain('maint-mode-seg');
    expect(html).not.toContain('set-maint-mode');
    expect(html).not.toContain('save-maint-threshold');
    expect(html).not.toContain('rename-maint-label');
    expect(html).not.toContain('mark-maint-done');
    expect(html).not.toContain('toggle-maint-disabled');
  });

  it('shows the shared tag exactly on the tasks the server flags as global (#2353)', () => {
    const data = {
      descaling: task('ok', { threshold_shots: 200, shotsSince: 10, global: false }),
      waterfilter: task('ok', { threshold_days: 90, daysSince: 10, global: true }),
      grinder_1: task('ok', { grinderName: 'Niche Zero', global: true }),
      grinder_: task('ok', { global: false }),
    };
    renderMaintenanceDashboard(data, 1);
    const rows = els.get('maintGrid')!.innerHTML.split('<button').slice(1);
    const rowOf = (name: string): string => rows.find(r => r.includes(`data-task="${name}"`)) ?? '';
    expect(rowOf('waterfilter')).toContain('<span class="badge">shared</span>');
    expect(rowOf('grinder_1')).toContain('<span class="badge">shared</span>');
    expect(rowOf('descaling')).not.toContain('<span class="badge">');
    expect(rowOf('grinder_')).not.toContain('<span class="badge">');
  });

  it('still shows the count text on the row', () => {
    const html = renderOne('backflush', { threshold_shots: 40, shotsSince: 12 });
    expect(html).toContain('12 / 40 Shots');
  });

  it('renders the machine scope as shared chips with only the chosen one pressed (#2093)', () => {
    const saved = S.machines;
    try {
      S.machines = [{ id: 1, name: 'Left' }, { id: 2, name: 'Right' }];
      renderMaintenanceDashboard(
        { backflush: task('ok', { threshold_shots: 40, shotsSince: 12 }) }, 2);

      const scope = els.get('maintScopeSeg')!.innerHTML;
      expect((scope.match(/class="chip" data-action="set-maint-scope"/g) || []).length).toBe(3);
      expect((scope.match(/aria-pressed="true"/g) || []).length).toBe(1);
      expect(scope).toMatch(/data-scope="2" aria-pressed="true"/);
      expect(scope).not.toMatch(/class="[^"]*\bactive\b/);
    } finally {
      S.machines = saved;
    }
  });
});

// #1923: the task row is the button; icon, title, chip, meta and the slim bar
// all live inside it, and every value is escaped.
type MaintRowTile = Parameters<MaintView['_maintRowHtml']>[0];
describe('_maintRowHtml (#1923)', () => {
  const rowTile = (overrides: Partial<MaintRowTile> = {}): MaintRowTile => ({
    task: 'backflush',
    d: task('ok', { threshold_shots: 20, shotsSince: 5 }),
    machineId: 1, machineName: null, isGlobal: false, showMachineTag: false,
    ...overrides,
  });

  it('carries the tile task and machine on the open action', () => {
    const html = _maintRowHtml(rowTile({ task: 'descaling', machineId: 7 }));
    expect(html).toContain('data-action="open-maint-task"');
    expect(html).toContain('data-task="descaling"');
    expect(html).toContain('data-machine-id="7"');
    expect(html).toContain('aria-haspopup="dialog"');
  });

  it('marks a due row with status-due', () => {
    const due = rowTile({ d: task('due', { threshold_shots: 20, shotsSince: 40 }) });
    expect(_maintRowHtml(due)).toContain('class="maint-row status-due"');
    expect(_maintRowHtml(due)).toContain('class="badge badge--err maint-row-status"');
  });

  it('shows the machine badge only when showMachineTag is set', () => {
    const hidden = rowTile({ machineName: 'Linea', showMachineTag: false });
    expect(_maintRowHtml(hidden)).not.toContain('<span class="badge">');
    const shown = rowTile({ machineName: 'Linea', showMachineTag: true });
    const html = _maintRowHtml(shown);
    expect(html).toContain('<span class="badge">Linea</span>');
    expect(html).toContain('Linea');
  });

  it('shows the shared tag for a global tile', () => {
    const html = _maintRowHtml(rowTile({ task: 'waterfilter', isGlobal: true }));
    expect(html).toContain('<span class="badge">');
    expect(html).toContain('shared');
  });

  it('shows the Auto badge only for a machine-synced last done', () => {
    const at = '2026-10-01T08:30:00.000Z';
    const synced = rowTile({
      d: task('ok', { machineSyncedAt: Date.parse(at), lastDate: at }),
    });
    expect(_maintRowHtml(synced)).toContain('badge badge--info');
    expect(_maintRowHtml(rowTile())).not.toContain('badge badge--info');
  });

  it('escapes a custom label containing markup', () => {
    const custom = rowTile({
      task: 'custom_1', d: task('due', { label: 'A < B' }),
    });
    const html = _maintRowHtml(custom);
    expect(html).toContain('A &lt; B');
    expect(html).not.toContain('A < B');
  });

  it('marks a paused row with status-paused and its own chip', () => {
    const paused = rowTile({ d: task('paused', { threshold_shots: 20, shotsSince: 5, lastDate: '2026-01-01T00:00:00.000Z' }) });
    const html = _maintRowHtml(paused);
    expect(html).toContain('class="maint-row status-paused"');
    expect(html).toContain('class="badge maint-row-status"');
    expect(html).toContain('>Paused</span>');
  });

  it('marks the just-finished row as fresh, and only when asked', () => {
    expect(_maintRowHtml(rowTile(), true)).toContain('maint-row--fresh');
    expect(_maintRowHtml(rowTile())).not.toContain('maint-row--fresh');
  });
});

// #1923: the log is rows, eight visible with the rest behind "Show all".
describe('renderMaintLog rows (#1923)', () => {
  let log: FakeEl;
  let count: { textContent: string };

  beforeEach(() => {
    log = fakeEl();
    count = { textContent: '' };
    (globalThis as unknown as Record<string, unknown>).document = {
      getElementById: (id: string) => (id === 'maintLog' ? log : id === 'maintLogCount' ? count : null),
    };
  });

  function entries(n: number): Parameters<typeof renderMaintLog>[0] {
    return Array.from({ length: n }, (_, i) => ({
      id: 100 + i, task: 'backflush', ts: 1767225600, machineId: 1,
      shotCountAtTime: 120 + i, notes: null,
    }));
  }

  it('keeps the first eight rows outside the fold', () => {
    renderMaintLog(entries(10));
    const fold = log.innerHTML.indexOf('<details');
    expect(fold).toBeGreaterThan(-1);
    const beforeFold = log.innerHTML.slice(0, fold);
    expect((beforeFold.match(/class="maint-log-row"/g) || []).length).toBe(8);
    expect((log.innerHTML.match(/class="maint-log-row"/g) || []).length).toBe(10);
  });

  it('folds the rest behind a Show all summary with the total', () => {
    renderMaintLog(entries(10));
    expect(log.innerHTML).toContain('class="analytics-more maint-log-more"');
    expect(log.innerHTML).toContain('Show all 10');
  });

  it('gives every row a delete action with its own id', () => {
    renderMaintLog(entries(10));
    for (const e of entries(10)) {
      expect(log.innerHTML).toContain(`data-action="delete-maint-log" data-id="${e.id}"`);
    }
  });

  it('names all machines under the shot count of a shared-equipment entry (#2294)', () => {
    renderMaintLog([
      { id: 1, task: 'waterfilter', ts: 1767225600, machineId: 1, shotCountAtTime: 279, shotScope: 'all', notes: null },
      { id: 2, task: 'backflush', ts: 1767225600, machineId: 1, shotCountAtTime: 120, shotScope: 'machine', notes: null },
    ]);
    expect(log.innerHTML).toContain('279 shots<br>all machines</span>');
    expect(log.innerHTML).toContain('120 shots</span>');
    expect((log.innerHTML.match(/all machines/g) || []).length).toBe(1);
  });

  it('tags a log row as shared only when the server counts all machines (#2353)', () => {
    const saved = S.machines;
    try {
      S.machines = [{ id: 1, name: 'Linea' }];
      renderMaintLog([
        { id: 1, task: 'waterfilter', ts: 1767225600, machineId: 1, shotCountAtTime: 279, shotScope: 'all', notes: null },
        { id: 2, task: 'backflush', ts: 1767225600, machineId: 1, shotCountAtTime: 271, shotScope: 'machine', notes: null },
      ]);
      const rows = log.innerHTML.split('class="maint-log-row"').slice(1);
      expect(rows[0]).toContain('<span class="badge">shared</span>');
      expect(rows[1]).not.toContain('shared');
      expect(rows[1]).toContain('<span class="badge">Linea</span>');
    } finally {
      S.machines = saved;
    }
  });

  it('offers no fold for eight entries or fewer', () => {
    renderMaintLog(entries(8));
    expect(log.innerHTML).not.toContain('<details');
  });
});

// #1639: the "Auto" badge must appear only when a task's last done date IS the
// machine's own service-log timestamp — not merely whenever machineSyncedAt is
// set. ApplyMachineServiceLog advances machineSyncedAt even when a newer manual
// "done" wins (lastDate unchanged), and a later manual "done" leaves a stale
// machineSyncedAt in place, so a non-null machineSyncedAt is not enough.
type MaintTaskArg = Parameters<MaintView['isAutoSynced']>[0];
describe('isAutoSynced (#1639)', () => {
  it('is true when the last done date is the machine timestamp', () => {
    const at = '2026-10-01T08:30:00.000Z';
    const d = task('ok', { machineSyncedAt: Date.parse(at), lastDate: at }) as unknown as MaintTaskArg;
    expect(isAutoSynced(d)).toBe(true);
  });

  it('is false when machineSyncedAt is older than a newer manual done', () => {
    const synced = '2026-09-01T08:30:00.000Z';
    const manual = '2026-10-01T08:30:00.000Z';
    const d = task('ok', { machineSyncedAt: Date.parse(synced), lastDate: manual }) as unknown as MaintTaskArg;
    expect(isAutoSynced(d)).toBe(false);
  });

  it('is false when the task has no machine sync at all', () => {
    const d = task('ok', { lastDate: '2026-10-01T08:30:00.000Z' }) as unknown as MaintTaskArg;
    expect(isAutoSynced(d)).toBe(false);
  });
});

type MaintTileArg = Parameters<MaintView['_maintVerdictState']>[0][number];
const tile = (name: string, status: string, overrides: MaintTaskOverrides = {}): MaintTileArg =>
  ({ task: name, d: task(status, overrides), machineId: 1, machineName: null, isGlobal: false, showMachineTag: false });

describe('_maintVerdictState (#1923)', () => {
  it('picks the due tile over a sooner one', () => {
    const tiles = [tile('soon-task', 'soon'), tile('due-task', 'due', { threshold_shots: 10, shotsSince: 20 })];
    const state = _maintVerdictState(tiles);
    expect(state.kind).toBe('due');
    expect(state.tile?.task).toBe('due-task');
  });

  it('counts a never-done task as never, and still reports due', () => {
    const state = _maintVerdictState([tile('backflush', 'never'), tile('descaling', 'ok')]);
    expect(state.kind).toBe('due');
    expect(state.dueCount).toBe(0);
    expect(state.neverCount).toBe(1);
  });

  it('counts due and never separately', () => {
    const state = _maintVerdictState([
      tile('a', 'due'), tile('b', 'never'), tile('c', 'soon'), tile('d', 'ok'),
    ]);
    expect(state.dueCount).toBe(1);
    expect(state.neverCount).toBe(1);
  });

  it('falls back to the highest-pct soon tile when nothing is due', () => {
    const low = tile('low', 'soon', {});
    low.d.pct = 0.7;
    const high = tile('high', 'soon', {});
    high.d.pct = 0.95;
    const state = _maintVerdictState([low, high, tile('ok', 'ok')]);
    expect(state.kind).toBe('soon');
    expect(state.tile?.task).toBe('high');
    expect(state.dueCount).toBe(0);
  });

  it('reports ok with the highest-pct tile when everything is fine', () => {
    const low = tile('low', 'ok', {});
    low.d.pct = 0.1;
    const high = tile('high', 'ok', {});
    high.d.pct = 0.6;
    const state = _maintVerdictState([low, high]);
    expect(state.kind).toBe('ok');
    expect(state.tile?.task).toBe('high');
  });

  it('ignores a paused tile when ranking, even at pct 1', () => {
    const paused = tile('paused-task', 'paused', {});
    paused.d.pct = 1;
    const ok = tile('ok-task', 'ok', {});
    ok.d.pct = 0.3;
    const state = _maintVerdictState([paused, ok]);
    expect(state.dueCount).toBe(0);
    expect(state.kind).toBe('ok');
    expect(state.tile?.task).toBe('ok-task');
  });

  it('reports empty when every tile is paused', () => {
    const state = _maintVerdictState([tile('a', 'paused'), tile('b', 'paused')]);
    expect(state.kind).toBe('empty');
    expect(state.tile).toBeNull();
    expect(state.dueCount).toBe(0);
  });

  it('reports empty for no tiles', () => {
    const state = _maintVerdictState([]);
    expect(state.kind).toBe('empty');
    expect(state.tile).toBeNull();
    expect(state.dueCount).toBe(0);
  });
});

describe('_maintCountText (#1923)', () => {
  it('still shows the numbers for a paused task that has been done before', () => {
    const text = _maintCountText('backflush', task('paused', {
      threshold_shots: 20, shotsSince: 25, lastDate: '2026-01-01T00:00:00.000Z',
    }));
    expect(text).toContain('25');
    expect(text).toContain('20');
  });

  it('falls back to the never-done text for a paused task with no last date', () => {
    const text = _maintCountText('backflush', task('paused', {
      threshold_shots: 20, shotsSince: 25, lastDate: null,
    }));
    expect(text).toBe('Never done');
  });
});

describe('_maintVerdictHtml (#1923)', () => {
  it('offers the done action for the due tile with its task, machine and text', () => {
    const dueTile = tile('descaling', 'due', { threshold_shots: 20, shotsSince: 40 });
    const html = _maintVerdictHtml(_maintVerdictState([dueTile]));
    expect(html).toContain('mark-maint-done');
    expect(html).toContain('data-task="descaling"');
    expect(html).toContain('data-machine-id="1"');
    expect(html).toContain('Descaling');
    expect(html).toContain('20 shots overdue');
  });

  it('offers no done action when nothing is due', () => {
    const ok = _maintVerdictHtml(_maintVerdictState([tile('backflush', 'ok')]));
    const soon = _maintVerdictHtml(_maintVerdictState([tile('backflush', 'soon')]));
    expect(ok).not.toContain('mark-maint-done');
    expect(soon).not.toContain('mark-maint-done');
  });

  it('puts the due count in the big number, due when > 0 and ok when 0', () => {
    const due = _maintVerdictHtml(_maintVerdictState([tile('a', 'due'), tile('b', 'never')]));
    expect(due).toMatch(/maint-verdict-num due">1</);
    const ok = _maintVerdictHtml(_maintVerdictState([tile('a', 'ok')]));
    expect(ok).toMatch(/maint-verdict-num ok">0</);
  });

  it('shows the never count in the sub line when both counts are above 0', () => {
    const both = _maintVerdictHtml(_maintVerdictState([tile('a', 'due'), tile('b', 'never')]));
    expect(both).toContain('· 1 × Never done');
    expect(both).toMatch(/analytics-verdict-score-lbl">Due</);
  });

  it('shows the never-done count with the Never done label when only never tasks exist', () => {
    const never = _maintVerdictHtml(_maintVerdictState([tile('a', 'never'), tile('b', 'never')]));
    expect(never).toMatch(/maint-verdict-num due">2</);
    expect(never).toMatch(/analytics-verdict-score-lbl">Never done</);
  });

  it('escapes a task name containing markup', () => {
    const custom = tile('custom_1', 'due', { label: 'A < B' });
    const html = _maintVerdictHtml(_maintVerdictState([custom]));
    expect(html).toContain('A &lt; B');
    expect(html).not.toContain('A < B');
  });

  it('shows the decorative cup only in the all-good state', () => {
    const ok = _maintVerdictHtml(_maintVerdictState([tile('backflush', 'ok')]));
    expect(ok).toContain('class="maint-cup"');
    expect(ok).toContain('aria-hidden="true"');
    const due = _maintVerdictHtml(_maintVerdictState([tile('a', 'due')]));
    const soon = _maintVerdictHtml(_maintVerdictState([tile('a', 'soon')]));
    expect(due).not.toContain('maint-cup');
    expect(soon).not.toContain('maint-cup');
  });
});
