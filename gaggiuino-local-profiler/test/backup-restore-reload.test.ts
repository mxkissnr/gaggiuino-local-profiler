// #684: after a successful restore, the app used to only refresh shots
// (window.loadData()) before showing the result message -- restored
// library/machines/settings/menu/etc. stayed stale until a manual reload.
//
// This drives the real restore confirm handler through a fake DOM (the same
// harness test/backup-modal-preview.test.ts uses) with a mocked successful
// postRestore, and records the order of the result dialog and location.reload()
// instead of grepping backup-modal.ts for the two calls.
import { describe, it, expect, beforeEach, vi } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const mocks = vi.hoisted(() => ({ postRestore: vi.fn(), confirmDialog: vi.fn() }));
vi.mock('../public-src/api/system.js', () => ({ requestBackup: vi.fn(), postRestore: mocks.postRestore }));
// The restore result is shown in the app's acknowledge-only dialog (#1962),
// not a browser alert; the mock records when it was shown and how it ended.
vi.mock('../public-src/components/confirm-dialog.js', () => ({
  confirmDialog: mocks.confirmDialog,
}));

interface FakeDoc {
  els: Record<string, FakeEl>;
  checkboxes: FakeEl[];
  createElement: () => FakeEl;
  getElementById: (id: string) => FakeEl;
  querySelectorAll: (selector: string) => FakeEl[];
}

class FakeEl {
  id = '';
  innerHTML = '';
  textContent = '';
  className = '';
  style: Record<string, string> = {};
  checked = false;
  disabled = false;
  value = '';
  hidden = false;
  children: FakeEl[] = [];
  onchange: (() => void) | null = null;
  oninput: (() => void) | null = null;
  onclick: (() => void) | null = null;
  private readonly doc: FakeDoc;
  readonly classList = {
    add: (_name: string): void => {},
    remove: (_name: string): void => {},
    contains: (_name: string): boolean => false,
    toggle: (_name: string, _on?: boolean): boolean => false,
  };

  constructor(doc: FakeDoc) {
    this.doc = doc;
  }

  addEventListener(_type: string, _fn: (...args: unknown[]) => void): void { /* module-load keydown wiring only */ }
  removeEventListener(_type: string, _fn: (...args: unknown[]) => void): void { /* no-op */ }
  appendChild(child: FakeEl): FakeEl { this.children.push(child); return child; }
  querySelector(_selector: string): FakeEl { return this.doc.createElement(); }
  querySelectorAll(): FakeEl[] { return []; }
}

function makeDocument(): FakeDoc {
  const els: Record<string, FakeEl> = {};
  const doc: FakeDoc = {
    els,
    checkboxes: [],
    createElement: () => new FakeEl(doc),
    getElementById: (id: string) => (els[id] ??= Object.assign(new FakeEl(doc), { id })),
    querySelectorAll: (selector: string) => (selector === '.backup-section-cb' ? doc.checkboxes : []),
  };
  return doc;
}

// A restore-file stub: only arrayBuffer() and value are read by the modal.
interface FileLike {
  arrayBuffer: () => Promise<ArrayBuffer>;
}
function jsonFile(bundle: Record<string, unknown>): FileLike {
  return {
    arrayBuffer: () => {
      const bytes = new TextEncoder().encode(JSON.stringify(bundle));
      return Promise.resolve(bytes.buffer);
    },
  };
}

function jsonResponse(body: unknown): Response {
  return { ok: true, status: 200, json: () => Promise.resolve(body) } as unknown as Response;
}
// postRestore's non-zip path resolves to the Response-like restore result the
// modal reads with .ok/.json().
function restoreResponse(body: unknown): { ok: boolean; status: number; json: () => Promise<unknown> } {
  return { ok: true, status: 200, json: () => Promise.resolve(body) };
}

async function flushPromises(times = 20): Promise<void> {
  for (let i = 0; i < times; i += 1) await Promise.resolve();
}

// Call order of the observable side effects of a successful restore.
const order: string[] = [];
let alertMsg: unknown;

let doc: FakeDoc = makeDocument();
g.document = doc;
g.location = { reload: (): void => { order.push('reload'); } };
const loadData = vi.fn();
g.window = { showToast: (): void => {}, loadData };

const { openBackupRestoreModal } = await import('../public-src/components/backup-modal.js');

beforeEach(() => {
  order.length = 0;
  alertMsg = undefined;
  loadData.mockReset();
  mocks.postRestore.mockReset();
  mocks.confirmDialog.mockReset();
  mocks.confirmDialog.mockImplementation((msg: unknown) => {
    alertMsg = msg;
    order.push('alert');
    return Promise.resolve(true);
  });
  doc = makeDocument();
  g.document = doc;
  const cb = doc.createElement();
  cb.value = 'shots';
  cb.checked = true;
  cb.disabled = false;
  doc.checkboxes.push(cb);
  // The dry-run preview (openBackupRestoreModal) gets a preview body; the real
  // restore (confirm) gets the applied-result body.
  mocks.postRestore.mockImplementation((opts: { dryRun?: boolean } | undefined) =>
    opts?.dryRun
      ? Promise.resolve(jsonResponse({ preview: { shots: 3 } }))
      : Promise.resolve(restoreResponse({ ok: true, shots: 3 })));
});

describe('restore confirm handler (#684)', () => {
  it('shows the result alert, then reloads, and never falls back to window.loadData', async () => {
    const input = { files: [jsonFile({ glp_backup: true, shots: [1] })], value: '' };
    await openBackupRestoreModal(input as unknown as HTMLInputElement);

    doc.getElementById('backupModalConfirmBtn').onclick?.();
    await flushPromises();

    expect(order).toContain('alert');
    expect(order).toContain('reload');
    expect(order.indexOf('alert')).toBeLessThan(order.indexOf('reload'));
    expect(order).not.toContain('loadData');
    expect(loadData).not.toHaveBeenCalled();
    // The dialog carries the restored-shot-count message, not an empty string.
    expect(typeof alertMsg).toBe('string');
    expect(String(alertMsg)).toContain('3');
  });

  it('does not reload before the alert, so the user sees the message first', async () => {
    const input = { files: [jsonFile({ glp_backup: true, shots: [1] })], value: '' };
    await openBackupRestoreModal(input as unknown as HTMLInputElement);

    doc.getElementById('backupModalConfirmBtn').onclick?.();
    await flushPromises();

    expect(order).toEqual(['alert', 'reload']);
  });
});

// Drives the modal through open (dry run) and confirm with the given dry-run
// preview and restore result; returns the postRestore options of the real
// restore call.
async function runRestore(preview: Record<string, unknown>, result: Record<string, unknown>, sections: string[], beforeConfirm?: () => void): Promise<Record<string, unknown>> {
  mocks.postRestore.mockClear();
  doc.checkboxes.length = 0;
  for (const key of sections) {
    const cb = doc.createElement();
    cb.value = key;
    cb.checked = true;
    doc.checkboxes.push(cb);
  }
  mocks.postRestore.mockImplementation((opts: { dryRun?: boolean } | undefined) =>
    opts?.dryRun
      ? Promise.resolve(jsonResponse({ preview }))
      : Promise.resolve(restoreResponse({ ok: true, ...result })));
  const input = { files: [jsonFile({ glp_backup: true, shots: [1] })], value: '' };
  await openBackupRestoreModal(input as unknown as HTMLInputElement);
  await flushPromises();
  beforeConfirm?.();
  doc.getElementById('backupModalConfirmBtn').onclick?.();
  await flushPromises();
  const calls = mocks.postRestore.mock.calls as unknown as [Record<string, unknown>][];
  const real = calls.map(c => c[0]).filter(o => !o.dryRun);
  expect(real).toHaveLength(1);
  return real[0] ?? {};
}

// The two blocks share the runRestore() driver above.
describe('restore dialog (#2287, #2288)', () => {
  describe('restore result (#2287)', () => {
    it("lists every restored section with its count", async () => {
      await runRestore({ shots: 3 }, { shots: 340, library: true, orders: 2, ordersTotal: 3, maintenance: 5, maintenanceTotal: 5, maintenanceLog: 20, maintenanceLogTotal: 20, machines: 2, settings: true, images: 141 }, ['shots', 'maintenance', 'orders', 'machines', 'settings']);
      expect(String(alertMsg).split('\n')).toEqual([
        'Restored:',
        '340 shots · library',
        '5 of 5 maintenance entries, 20 of 20 log entries',
        '2 of 3 orders',
        '2 machines',
        'settings',
        '141 images',
      ]);
    });
  });

  it('names the shot notes left out as invalid, and only when there are any', async () => {
    await runRestore({ shots: 3 }, { shots: 3, library: true, annotationsSkipped: 2 }, ['shots']);
    expect(String(alertMsg)).toContain('The notes and ratings of 2 shots are invalid and are left out');
    await runRestore({ shots: 3 }, { shots: 3, library: true, annotationsSkipped: 0 }, ['shots']);
    expect(String(alertMsg)).not.toContain('invalid');
  });

  describe('restore MQTT choice (#2288)', () => {
    it("offers the choice only when the dry run reports MQTT settings", async () => {
      await runRestore({ settings: true, mqttPresent: false }, { settings: true }, ['settings']);
      expect(doc.getElementById('backupRestoreMqttRow').style.display).toBe('none');
      await runRestore({ settings: true, mqttPresent: true }, { settings: true }, ['settings']);
      expect(doc.getElementById('backupRestoreMqttRow').style.display).toBe('');
    });

    it("keeps this install's MQTT settings unless the box is checked", async () => {
      const opts = await runRestore({ settings: true, mqttPresent: true }, { settings: true, mqttPresent: true, mqttRestored: false, secretsPresent: true, secretsRestored: true }, ['settings']);
      expect(opts.restoreMqtt).toBe(false);
      // The box starts unchecked and the dry runs already carry the choice, so
      // the preview can tell the user the login will be kept.
      expect(doc.getElementById('backupRestoreMqttCb').checked).toBe(false);
      const dry = (mocks.postRestore.mock.calls as unknown as [Record<string, unknown>][])
        .map(c => c[0]).filter(o => o.dryRun);
      expect(dry.length).toBeGreaterThan(0);
      expect(dry.every(o => o.restoreMqtt === false)).toBe(true);
      expect(String(alertMsg)).toContain('MQTT settings: this install kept its own.');
      expect(String(alertMsg)).toContain('API token restored; this install keeps its MQTT login.');
    });

    it("sends the choice when the box is checked", async () => {
      const opts = await runRestore({ settings: true, mqttPresent: true }, { settings: true, mqttPresent: true, mqttRestored: true, secretsPresent: true, secretsRestored: true }, ['settings'], () => {
        doc.getElementById('backupRestoreMqttCb').checked = true;
      });
      expect(opts.restoreMqtt).toBe(true);
      expect(String(alertMsg)).not.toContain('kept its own');
      expect(String(alertMsg)).toContain('API token & MQTT login restored.');
    });
  });
});
