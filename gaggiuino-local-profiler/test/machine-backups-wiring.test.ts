// #1878 W: the wiring of the machine backups sheet into Settings → Machines —
// the Backups action in the machine dialog's ⋯ menu (#2038 moved it there from
// the row) and the "update without a backup" override after a failed
// pre-update backup. The sheet itself is covered by
// machine-backups-sheet.test.ts and is mocked here.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import type { FirmwareProgress, FirmwareVersion, MachineSystemSettings } from '../public-src/api/types.js';
import type { TranslationValue } from '../public-src/i18n.js';

// The tests watch toasts on their window stub.
vi.mock('../public-src/components/toast.js', () => ({
  showToast: (...args: unknown[]) => { (globalThis as unknown as { window?: { showToast?: (...a: unknown[]) => void } }).window?.showToast?.(...args); },
}));

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (same bridge as the firmware tests).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.window ??= globalThis;

interface Fake {
  innerHTML: string; className: string; textContent: string; title: string;
  value: string; checked: boolean;
  style: Record<string, string>; disabled: boolean; dataset: Record<string, string>;
  handlers: Record<string, () => void>; children: Fake[];
  addEventListener(type: string, fn: () => void): void;
  querySelector(sel: string): Fake; removeAttribute(name: string): void;
  remove(): void; setAttribute(name: string, value: string): void;
  appendChild(child: Fake): void;
}

// Each fake caches its own querySelector result, so the listener the component
// binds to `.machine-backups-btn` can be found again by the test.
function fake(): Fake {
  const kids: Record<string, Fake> = {};
  const el: Fake = {
    innerHTML: '', className: '', textContent: '', title: '', value: '', checked: false,
    style: {}, disabled: false, dataset: {},
    handlers: {}, children: [],
    addEventListener(type, fn) { el.handlers[type] = fn; },
    querySelector(sel) { return (kids[sel] ??= fake()); },
    removeAttribute() { /* no-op */ }, remove() { /* no-op */ }, setAttribute() { /* no-op */ },
    appendChild(child) { el.children.push(child); },
  };
  return el;
}

const list = fake();
// The machine form's fields are static in index.html; openMachineForm() reads
// them by id. Only those ids get a fake, so the theme/backup helpers that
// look up their own wrappers still see nothing and no-op.
const FORM_IDS = [
  'machineFormCard', 'machineFormId', 'machineFormName', 'machineFormType', 'machineFormHost',
  'machineFormSwitch', 'machineFormWaterSensor', 'machineFormTestResult',
  'machineReleaseChannelRow', 'machineFormReleaseChannel',
];
const formElements: Record<string, Fake> = {};
g.document = {
  getElementById: (id: string) => (id === 'machinesList'
    ? list
    : FORM_IDS.includes(id) ? (formElements[id] ??= fake()) : undefined),
  createElement: () => fake(), querySelectorAll: () => [],
};
const toast = vi.fn<(message: string) => void>();
g.showToast = toast;
const fetchMock = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>();
g.fetch = fetchMock;

const apiMocks = vi.hoisted(() => ({
  getFirmwareProgress: vi.fn<(machineId: string | number) => Promise<FirmwareProgress | null>>(),
  triggerFirmwareUpdate: vi.fn<(machineId: string | number, skipBackup?: boolean) => Promise<Response>>(),
  getFirmwareVersion: vi.fn<(machineId: string | number) => Promise<FirmwareVersion | null>>(),
  getMachineSettings: vi.fn<(machineId: string | number, category: string) => Promise<MachineSystemSettings | null>>(),
}));

type MachinesApi = typeof import('../public-src/api/machines.js');
type BackupsApi = typeof import('../public-src/components/machine-backups.js');

vi.mock('../public-src/api/machines.js', async (importOriginal) => ({
  ...(await importOriginal<MachinesApi>()),
  getFirmwareProgress: apiMocks.getFirmwareProgress,
  triggerFirmwareUpdate: apiMocks.triggerFirmwareUpdate,
  getFirmwareVersion: apiMocks.getFirmwareVersion,
  getMachineSettings: apiMocks.getMachineSettings,
}));

const sheetMock = vi.hoisted(() => ({
  openMachineBackups: vi.fn<(machineId: number, anchor: HTMLElement | null) => Promise<void>>(),
  confirmUpdateWithoutBackup: vi.fn<() => boolean>(),
}));

// The button markup stays real; only opening the sheet and the confirm dialog
// are replaced.
vi.mock('../public-src/components/machine-backups.js', async (importOriginal) => ({
  ...(await importOriginal<BackupsApi>()),
  openMachineBackups: sheetMock.openMachineBackups,
  confirmUpdateWithoutBackup: sheetMock.confirmUpdateWithoutBackup,
}));

const realApi = await vi.importActual<MachinesApi>('../public-src/api/machines.js');
const { S } = await import('../public-src/state/index.js');
const { t } = await import('../public-src/i18n.js');
const { machineDialogActionsHtml, openMachineForm, renderMachinesList, triggerMachineFirmwareUpdate, wireMachineDialogActions }
  = await import('../public-src/components/machines-settings.js');

type MachineFormArg = NonNullable<Parameters<typeof machineDialogActionsHtml>[0]>;
const en = (await import('../public-src/i18n/en.js')).default;

function formatter(value: TranslationValue | undefined): (...args: unknown[]) => string {
  if (typeof value !== 'function') throw new TypeError('expected an i18n formatter');
  return value;
}

const failed = (status: number, body: Record<string, unknown>): Response =>
  ({ ok: false, status, json: () => Promise.resolve(body) } as unknown as Response);
const ok = (): Response => ({ ok: true, status: 200, json: () => Promise.resolve({}) } as unknown as Response);
// The firmware path only touches the members the fakes carry.
const asRow = (el: Fake): HTMLElement => el as unknown as HTMLElement;
const banner = '.machine-firmware-update-banner';
const button = '.machine-firmware-update-btn';

describe('the firmware update API body (#1878)', () => {
  S.currentLang = 'en';

  it('sends skipBackup only after the override', async () => {
    fetchMock.mockReset();
    fetchMock.mockResolvedValue(ok());
    await realApi.triggerFirmwareUpdate(3);
    await realApi.triggerFirmwareUpdate(3, true);
    await realApi.triggerFirmwareUpdate('3', false);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    for (const call of fetchMock.mock.calls) expect(call[0]).toBe('api/machine/firmware/update');
    expect(fetchMock.mock.calls[0]?.[1]?.body).toBe('{"machineId":3}');
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe('{"machineId":3,"skipBackup":true}');
    expect(fetchMock.mock.calls[2]?.[1]?.body).toBe('{"machineId":3}');
  });
});

describe('triggerMachineFirmwareUpdate with a failed pre-update backup (#1878)', () => {
  S.currentLang = 'en';

  beforeEach(() => {
    vi.useFakeTimers();
    apiMocks.getFirmwareProgress.mockResolvedValue({ status: 'IDLE' });
  });

  afterEach(async () => {
    await vi.advanceTimersByTimeAsync(0);
    vi.clearAllTimers();
    apiMocks.getFirmwareProgress.mockReset();
    apiMocks.triggerFirmwareUpdate.mockReset();
    sheetMock.confirmUpdateWithoutBackup.mockReset();
    toast.mockReset();
  });

  it('offers the override when the backup before the update failed', async () => {
    const row = fake();
    apiMocks.triggerFirmwareUpdate.mockResolvedValue(failed(502, { error: 'x', code: 'pre_update_backup_failed' }));
    sheetMock.confirmUpdateWithoutBackup.mockReturnValue(false);
    await triggerMachineFirmwareUpdate(9201, asRow(row));
    expect(sheetMock.confirmUpdateWithoutBackup).toHaveBeenCalledTimes(1);
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenCalledTimes(1);
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenCalledWith(9201, false);
    expect(toast).not.toHaveBeenCalled();
    expect(row.querySelector(banner).style.display).toBe('');
    expect(row.querySelector(button).disabled).toBe(false);
  });

  it('resends with skipBackup only when the user confirms', async () => {
    const row = fake();
    apiMocks.triggerFirmwareUpdate
      .mockResolvedValueOnce(failed(502, { error: 'x', code: 'pre_update_backup_failed' }))
      .mockResolvedValueOnce(ok());
    sheetMock.confirmUpdateWithoutBackup.mockReturnValue(true);
    await triggerMachineFirmwareUpdate(9201, asRow(row));
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenCalledTimes(2);
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenNthCalledWith(1, 9201, false);
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenNthCalledWith(2, 9201, true);
    expect(row.querySelector(button).disabled).toBe(true);
    expect(toast).not.toHaveBeenCalled();
  });

  it('keeps the generic toast for every other failure', async () => {
    const expected = formatter(en.settings_machine_firmware_trigger_failed)('busy');
    for (const [status, code] of [[409, 'operation_running'], [502, 'machine_unreachable']] as const) {
      apiMocks.triggerFirmwareUpdate.mockResolvedValueOnce(failed(status, { error: 'busy', code }));
      const row = fake();
      await triggerMachineFirmwareUpdate(9203, asRow(row));
      expect(sheetMock.confirmUpdateWithoutBackup).not.toHaveBeenCalled();
      expect(toast).toHaveBeenCalledTimes(1);
      expect(toast).toHaveBeenCalledWith(expected);
      toast.mockReset();
    }
  });

  it('never offers the override on a post that already skipped the backup', async () => {
    apiMocks.triggerFirmwareUpdate.mockResolvedValueOnce(failed(502, { error: 'busy', code: 'pre_update_backup_failed' }));
    const row = fake();
    await triggerMachineFirmwareUpdate(9202, asRow(row), true);
    expect(sheetMock.confirmUpdateWithoutBackup).not.toHaveBeenCalled();
    expect(apiMocks.triggerFirmwareUpdate).toHaveBeenCalledTimes(1);
    expect(toast).toHaveBeenCalledTimes(1);
    expect(toast).toHaveBeenCalledWith(formatter(en.settings_machine_firmware_trigger_failed)('busy'));
  });
});

describe('the Backups action in the machine dialog (#1878, #2038)', () => {
  S.currentLang = 'en';

  beforeEach(() => {
    list.children.length = 0;
    list.innerHTML = '';
    apiMocks.getFirmwareVersion.mockResolvedValue(null);
    apiMocks.getFirmwareProgress.mockResolvedValue({ status: 'IDLE' });
    sheetMock.openMachineBackups.mockReset();
    S.machines = [
      { id: 1, name: 'Gaggia', type: 'gaggiuino', isDefault: true },
      { id: 2, name: 'Mate', type: 'gaggimate' },
      { id: 3, name: 'DIY', type: 'other' },
    ];
    S.allShots = [];
  });

  it('offers Backups in the dialog menu of Gaggiuino and GaggiMate machines', () => {
    const [gaggiuino, gaggimate, other] = S.machines as unknown as MachineFormArg[];
    if (!gaggiuino || !gaggimate || !other) throw new Error('expected three machines');

    const gMarkup = machineDialogActionsHtml(gaggiuino);
    const backups = gMarkup.indexOf('class="lib-sheet-menu-item machine-backups-btn"><svg class="rail-icon sm"');
    expect(gMarkup).toContain('</svg> Backups</button>');
    expect(backups).toBeGreaterThanOrEqual(0);
    expect(gMarkup.indexOf('machine-delete-btn')).toBeGreaterThan(backups);
    expect(gMarkup).not.toContain('machine-set-default-btn');

    const mMarkup = machineDialogActionsHtml(gaggimate);
    expect(mMarkup).toContain('machine-backups-btn');
    expect(machineDialogActionsHtml(other)).not.toContain('machine-backups-btn');
    expect(mMarkup.indexOf('machine-set-default-btn')).toBeGreaterThanOrEqual(0);
    expect(mMarkup.indexOf('machine-delete-btn')).toBeGreaterThan(mMarkup.indexOf('machine-set-default-btn'));

    // The menu's Backups uses the machine's row as its popover anchor.
    const root = fake();
    wireMachineDialogActions(asRow(root), gaggiuino);
    root.querySelector('.machine-backups-btn').handlers.click?.();
    expect(sheetMock.openMachineBackups).toHaveBeenCalledWith(1, list.querySelector('.machine-row[data-machine-id="1"]'));
  });

  it('gives every dialog menu entry an icon and puts Delete after a separator (#2172)', () => {
    const [gaggiuino, gaggimate] = S.machines as unknown as MachineFormArg[];
    if (!gaggiuino || !gaggimate) throw new Error('expected two machines');

    const gMarkup = machineDialogActionsHtml(gaggiuino);
    const backups = gMarkup.indexOf('class="lib-sheet-menu-item machine-backups-btn"');
    const sep = gMarkup.indexOf('class="lib-sheet-menu-sep"');
    const del = gMarkup.indexOf('class="lib-sheet-menu-item del machine-delete-btn">');
    expect(backups).toBeGreaterThanOrEqual(0);
    expect(sep).toBeGreaterThan(backups);
    expect(del).toBeGreaterThan(sep);
    expect(gMarkup).toContain(`</svg> ${t('settings_machine_delete')}</button>`);

    const mMarkup = machineDialogActionsHtml(gaggimate);
    expect(mMarkup).toContain('class="lib-sheet-menu-item machine-set-default-btn"><svg class="rail-icon sm star-glyph"');
    expect(mMarkup.indexOf('class="lib-sheet-menu-sep"')).toBeLessThan(mMarkup.indexOf('machine-delete-btn'));

    const defaultMarkup = machineDialogActionsHtml({ ...gaggimate, isDefault: true });
    expect(defaultMarkup).toContain('machine-delete-btn');
    expect(defaultMarkup).not.toContain('lib-sheet-menu-sep');
  });

  it('renders machine rows without action buttons', () => {
    renderMachinesList();
    const rows = list.children;
    expect(rows).toHaveLength(3);
    for (const row of rows) {
      expect(row.innerHTML).toContain('machine-row-main');
      for (const cls of ['machine-edit-btn', 'machine-backups-btn', 'machine-set-default-btn', 'machine-delete-btn', 'lib-sheet-more']) {
        expect(row.innerHTML).not.toContain(cls);
      }
    }
  });
});

describe('the shipped docs, styles and changelog (#1878)', () => {
  const read = (path: string): string => readFileSync(new URL(path, import.meta.url), 'utf8');

  it('documents the feature in both languages, before the HA theme section', () => {
    const docs = read('../DOCS.md');
    const docsDe = read('../DOCS.de.md');
    expect(docs).toContain('### Machine settings backups');
    expect(docs.indexOf('### Machine settings backups')).toBeLessThan(docs.indexOf('### HA theme'));
    expect(docsDe).toContain('### Maschinen-Backups');
    expect(docsDe.indexOf('### Maschinen-Backups')).toBeLessThan(docsDe.indexOf('### HA-Theme'));
    expect(read('../../README.md')).toContain('- **Machine settings backups** - ');
  });

  it('styles the sheet with the shared buttons and a 44 px pick target', () => {
    const css = read('../public-src/style.css');
    expect(css).toContain('.mbk-sheet {');
    expect(read('../public-src/components/machine-backups.ts')).toContain('class="btn btn--primary" data-mbk-action="backup"');
    const pickWrap = css.slice(css.indexOf('.mbk-pick-wrap {'));
    expect(pickWrap.slice(0, pickWrap.indexOf('}'))).toContain('min-height:44px');
  });
});

// #2284: renderMachinesList() runs several times during page load. The
// firmware check a row starts must be shared by a later render of the same
// machine while it is still running, and fetched again once it has settled.
describe('firmware check during list re-renders (#2284)', () => {
  S.currentLang = 'en';

  let hostSeq = 0;

  beforeEach(async () => {
    list.children.length = 0;
    list.innerHTML = '';
    apiMocks.getFirmwareVersion.mockReset();
    // Let a check left running by a previous test settle so it is not shared
    // into this one.
    await new Promise(res => setTimeout(res, 0));
    // #2432: a settled check is reused for a minute, keyed by machine and
    // host. A per-test host keeps a check from an earlier test out.
    S.machines = [{ id: 1, name: 'Gaggia', type: 'gaggiuino', isDefault: true, host: `fw${++hostSeq}.local` }];
    S.allShots = [];
  });

  it('rows rendered while a firmware check runs share it', async () => {
    let resolveVersion!: (value: FirmwareVersion | null) => void;
    apiMocks.getFirmwareVersion.mockReturnValue(
      new Promise<FirmwareVersion | null>(res => { resolveVersion = res; }),
    );

    renderMachinesList();
    renderMachinesList();
    expect(apiMocks.getFirmwareVersion).toHaveBeenCalledTimes(1);
    expect(apiMocks.getFirmwareVersion).toHaveBeenCalledWith(1);

    resolveVersion(null);
    await new Promise(res => setTimeout(res, 0));

    // #2432: the two renders above shared one in-flight check. The third one,
    // after the settle, reuses the settled result, so the count stays (1).
    renderMachinesList();
    expect(apiMocks.getFirmwareVersion).toHaveBeenCalledTimes(1);
  });

  it('a settled firmware check is asked again when the host changes (#2432)', async () => {
    apiMocks.getFirmwareVersion.mockResolvedValue(null);

    renderMachinesList();
    await new Promise(res => setTimeout(res, 0));
    expect(apiMocks.getFirmwareVersion).toHaveBeenCalledTimes(1);

    const machine = S.machines[0];
    if (!machine) throw new Error('expected a machine');
    // Keyed by machine and host: rewriting S.machines[0].host has to start a
    // new check instead of reusing the settled one.
    machine.host = 'changed.local';
    expect(S.machines[0]?.host).toBe('changed.local');
    renderMachinesList();
    await new Promise(res => setTimeout(res, 0));
    expect(apiMocks.getFirmwareVersion).toHaveBeenCalledTimes(2);
  });
});

// #2422: a fresh install seeds a default Gaggiuino machine (id 1) whose host is
// still empty. Opening its form asked for GET api/machine/settings?category=system,
// which the server can only answer with 502 for a machine it cannot reach; the
// release channel is loaded only once the machine has an address.
describe('the machine form release channel (#2422)', () => {
  S.currentLang = 'en';

  it('opening the form of a machine without host asks for no machine settings (#2422)', async () => {
    apiMocks.getMachineSettings.mockReset();
    apiMocks.getMachineSettings.mockResolvedValue(null);

    openMachineForm({ id: 1, name: 'Gaggiuino', type: 'gaggiuino', isDefault: true, host: '' }, { inline: true });
    await new Promise(res => setTimeout(res, 0));
    expect(apiMocks.getMachineSettings).not.toHaveBeenCalled();

    openMachineForm({ id: 1, name: 'Gaggiuino', type: 'gaggiuino', isDefault: true, host: 'gaggiuino.local' }, { inline: true });
    await vi.waitFor(() => expect(apiMocks.getMachineSettings).toHaveBeenCalledWith(1, 'system'));
    expect(apiMocks.getMachineSettings).toHaveBeenCalledTimes(1);
  });
});
