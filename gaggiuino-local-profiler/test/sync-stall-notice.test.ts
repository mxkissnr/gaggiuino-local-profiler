// #2351: the stalled-sync notice in Settings → Machines. Go reports a stalled
// machine in GET /api/status machines[].syncStalled; the notice sits at that
// machine's row (keyed by machine id) and its button asks the server for a new
// shot numbering. A small fake DOM stands in for #machinesList and its rows.
import { describe, it, expect, beforeEach, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  confirmDialog: vi.fn<(message: string, opts?: { confirmLabel?: string }) => Promise<boolean>>(),
  showToast: vi.fn<(message: string) => void>(),
  startNewShotEpoch: vi.fn<(id: string | number) => Promise<Response>>(),
  triggerSync: vi.fn<() => Promise<Response>>(),
}));

vi.mock('../public-src/components/confirm-dialog.js', () => ({ confirmDialog: mocks.confirmDialog }));
vi.mock('../public-src/components/toast.js', () => ({ showToast: mocks.showToast }));
vi.mock('../public-src/api/machines.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/machines.js')>()),
  startNewShotEpoch: mocks.startNewShotEpoch,
}));
vi.mock('../public-src/api/system.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/system.js')>()),
  triggerSync: mocks.triggerSync,
}));

class FakeEl {
  className = '';
  innerHTML = '';
  disabled = false;
  dataset: Record<string, string> = {};
  attrs: Record<string, string> = {};
  children: FakeEl[] = [];
  parent: FakeEl | null = null;
  listeners: Record<string, () => void> = {};
  action: FakeEl | null = null;
  setAttribute(name: string, value: string): void { this.attrs[name] = value; }
  addEventListener(type: string, fn: () => void): void { this.listeners[type] = fn; }
  appendChild(child: FakeEl): FakeEl { child.parent = this; this.children.push(child); return child; }
  remove(): void {
    if (this.parent) this.parent.children = this.parent.children.filter(c => c !== this);
    this.parent = null;
  }
  // The notice's button lives in its innerHTML; every other lookup searches
  // the real children by class name.
  querySelector(sel: string): FakeEl | null {
    const cls = sel.replace(/^\./, '');
    if (cls === 'machine-row-sync-stall-action' && this.innerHTML.includes(cls)) return (this.action ??= new FakeEl());
    return this.children.find(c => c.className.split(' ').includes(cls)) ?? null;
  }
  querySelectorAll(sel: string): FakeEl[] {
    const cls = sel.replace(/^\./, '');
    return this.children.filter(c => c.className.split(' ').includes(cls));
  }
}

const list = new FakeEl();
vi.stubGlobal('document', {
  getElementById: (id: string) => (id === 'machinesList' ? list : null),
  createElement: () => new FakeEl(),
  body: { classList: { add: () => {}, remove: () => {} } },
});

const { noteSyncStalls, stalledMachineIds } = await import('../public-src/components/sync-stall.js');
const { t } = await import('../public-src/i18n.js');

function row(id: number): FakeEl {
  const r = new FakeEl();
  r.className = 'machine-row';
  r.dataset.machineId = String(id);
  return list.appendChild(r);
}

const notice = (r: FakeEl): FakeEl | null => r.querySelector('.machine-row-sync-stall');

describe('stalled-sync notice (#2351)', () => {
  let row1: FakeEl;
  let row2: FakeEl;

  beforeEach(() => {
    list.children = [];
    row1 = row(1);
    row2 = row(2);
    mocks.confirmDialog.mockReset().mockResolvedValue(true);
    mocks.showToast.mockReset();
    mocks.startNewShotEpoch.mockReset().mockResolvedValue(new Response('{"ok":true,"epoch":1}', { status: 200 }));
    mocks.triggerSync.mockReset().mockResolvedValue(new Response('{"ok":true}', { status: 200 }));
  });

  it('keeps only the machines the server marks stalled', () => {
    const ids = stalledMachineIds([{ id: 1, syncStalled: true }, { id: 2 }, { id: 3, syncStalled: false }, { syncStalled: true }]);
    expect([...ids]).toEqual([1]);
  });

  it('shows the notice only at the stalled machine row', () => {
    noteSyncStalls([{ id: 1 }, { id: 2, syncStalled: true }]);
    expect(notice(row1)).toBeNull();
    const box = notice(row2);
    expect(box?.className).toBe('machine-row-sync-stall');
    expect(box?.attrs.role).toBe('status');
    expect(box?.innerHTML).toContain(t('settings_machine_sync_stall_badge'));
    expect(box?.innerHTML).toContain(t('settings_machine_sync_stall_desc'));
    expect(box?.innerHTML).toContain(t('settings_machine_sync_stall_action'));
    expect(box?.innerHTML).toContain('btn btn--tonal machine-row-sync-stall-action');
  });

  it('shows no notice for machines that sync normally', () => {
    noteSyncStalls([{ id: 1 }, { id: 2, syncStalled: false }]);
    expect(notice(row1)).toBeNull();
    expect(notice(row2)).toBeNull();
  });

  it('removes the notice once the server no longer reports the stall', () => {
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    const first = notice(row2);
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    expect(notice(row2)).toBe(first);
    noteSyncStalls([{ id: 2 }]);
    expect(notice(row2)).toBeNull();
  });

  it('button confirms, starts the new numbering and removes the notice', async () => {
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    notice(row2)?.action?.listeners.click?.();
    await vi.waitFor(() => expect(mocks.showToast).toHaveBeenCalledWith(t('settings_machine_sync_stall_done')));
    expect(mocks.confirmDialog).toHaveBeenCalledWith(t('settings_machine_sync_stall_confirm'), { confirmLabel: t('settings_machine_sync_stall_action') });
    expect(mocks.startNewShotEpoch).toHaveBeenCalledWith(2);
    expect(mocks.triggerSync).toHaveBeenCalledTimes(1);
    expect(notice(row2)).toBeNull();
  });

  it('a cancelled confirmation sends nothing and keeps the notice', async () => {
    mocks.confirmDialog.mockResolvedValue(false);
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    const button = notice(row2)?.action;
    button?.listeners.click?.();
    await vi.waitFor(() => expect(button?.disabled).toBe(false));
    expect(mocks.startNewShotEpoch).not.toHaveBeenCalled();
    expect(notice(row2)).not.toBeNull();
  });

  it('a failed request keeps the notice and says so', async () => {
    mocks.startNewShotEpoch.mockResolvedValue(new Response('{"error":"x"}', { status: 500 }));
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    const button = notice(row2)?.action;
    button?.listeners.click?.();
    await vi.waitFor(() => expect(mocks.showToast).toHaveBeenCalledWith(t('settings_machine_sync_stall_failed')));
    expect(notice(row2)).not.toBeNull();
    expect(button?.disabled).toBe(false);
    expect(mocks.triggerSync).not.toHaveBeenCalled();
  });

  it('treats 409 not_stalled as already done', async () => {
    mocks.startNewShotEpoch.mockResolvedValue(new Response('{"error":"x","code":"not_stalled"}', { status: 409 }));
    noteSyncStalls([{ id: 2, syncStalled: true }]);
    notice(row2)?.action?.listeners.click?.();
    await vi.waitFor(() => expect(mocks.showToast).toHaveBeenCalledWith(t('settings_machine_sync_stall_done')));
    expect(notice(row2)).toBeNull();
  });
});
